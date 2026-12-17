//go:build windows

package overlay

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Windows' own text recognizer (Windows.Media.Ocr) reads the tooltip of an
// item the game will not copy, such as a gem socketed in the Skills panel. It
// ships with Windows, so nothing extra is installed; it is reached through
// the bare WinRT ABI, the interface layouts below come from the SDK headers.

var (
	combase                    = syscall.NewLazyDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoUninitialize         = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRaw    = combase.NewProc("WindowsGetStringRawBuffer")

	gdi32                      = syscall.NewLazyDLL("gdi32.dll")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
)

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	iidOcrEngineStatics      = guid{0x5bffa85a, 0x3384, 0x3540, [8]byte{0x99, 0x40, 0x69, 0x91, 0x20, 0xd4, 0x28, 0xa8}}
	iidSoftwareBitmapStatics = guid{0xdf0385db, 0x672f, 0x4a9d, [8]byte{0x80, 0x6e, 0xc2, 0x44, 0x2f, 0x34, 0x3e, 0x86}}
	iidCryptoBufferStatics   = guid{0x320b7e22, 0x3cb0, 0x4cdf, [8]byte{0x86, 0x63, 0x1d, 0x28, 0x91, 0x00, 0x65, 0xeb}}
	iidLanguageFactory       = guid{0x9b0252ac, 0x0c27, 0x44f8, [8]byte{0xb7, 0x92, 0x97, 0x93, 0xfb, 0x66, 0xc6, 0x3e}}
	iidAsyncInfo             = guid{0x00000036, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	errOcrUnavailable        = errors.New("windows ocr is not available")
	recognizeTimeout         = 4 * time.Second
)

const (
	bitmapPixelFormatBgra8    = 87
	asyncStatusStarted        = 0
	asyncStatusCompleted      = 1
	roInitMultithreaded       = 1
	rpcEChangedMode           = 0x80010106
	srcCopy                   = 0x00CC0020
	dibRGBColors              = 0
	vtableQueryInterface      = 0
	vtableRelease             = 2
	vtableVectorGetAt         = 6
	vtableVectorSize          = 7
	vtableAsyncGetResults     = 8
	vtableAsyncInfoStatus     = 7
	vtableStaticsTryCreate    = 9
	vtableStaticsUserProfile  = 10
	vtableEngineRecognize     = 6
	vtableResultLines         = 6
	vtableResultTextAngle     = 7
	vtableReferenceValue      = 6
	vtableLineWords           = 6
	vtableLineText            = 7
	vtableWordRect            = 6
	vtableWordText            = 7
	vtableBitmapFromBuffer    = 9
	vtableBufferFromByteArray = 9
	vtableLanguageCreate      = 6
)

// comObject is a WinRT interface pointer: its first field is the vtable.
type comObject struct{ vtbl *[64]uintptr }

func (o *comObject) call(index int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[index], all...)
	if int32(r) < 0 {
		return fmt.Errorf("winrt call %d: 0x%08x", index, uint32(r))
	}
	return nil
}

func (o *comObject) release() {
	if o != nil {
		_ = o.call(vtableRelease)
	}
}

type hstring uintptr

func newHString(s string) (hstring, error) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h hstring
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	if int32(r) < 0 {
		return 0, fmt.Errorf("WindowsCreateString: 0x%08x", uint32(r))
	}
	return h, nil
}

func (h hstring) String() string {
	if h == 0 {
		return ""
	}
	var n uint32
	p, _, _ := procWindowsGetStringRaw.Call(uintptr(h), uintptr(unsafe.Pointer(&n)))
	if p == 0 || n == 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
}

func (h hstring) free() {
	if h != 0 {
		procWindowsDeleteString.Call(uintptr(h))
	}
}

func activationFactory(class string, iid *guid) (*comObject, error) {
	name, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer name.free()
	var f *comObject
	r, _, _ := procRoGetActivationFactory.Call(uintptr(name), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f)))
	if int32(r) < 0 || f == nil {
		return nil, fmt.Errorf("%s: 0x%08x", class, uint32(r))
	}
	return f, nil
}

// ReadGameText captures the game window hwnd, while it is in front, and returns
// the text lines Windows recognizes on it, in screen pixels, with the cursor
// position.
func ReadGameText(hwnd uintptr) ([]OcrLine, int, int, error) {
	area, ok := clientRect(hwnd)
	if !ok || area.width() <= 0 || area.height() <= 0 {
		return nil, 0, 0, errors.New("game window has no area")
	}
	// Where the cursor is in the picture: recognizing it takes a while, and the
	// player moves on.
	cx, cy, _ := CursorPosition()
	if ForegroundWindow() != hwnd {
		return nil, 0, 0, errors.New("the game is not in front")
	}
	pixels, err := captureScreen(area, srcCopy)
	if err != nil {
		return nil, 0, 0, err
	}
	lines, err := recognizeLines(pixels, int(area.width()), int(area.height()))
	if err != nil {
		return nil, 0, 0, err
	}
	for i := range lines {
		lines[i].X += float64(area.Left)
		lines[i].Y += float64(area.Top)
	}
	return lines, cx, cy, nil
}

type bitmapInfo struct {
	size                     uint32
	width, height            int32
	planes, bitCount         uint16
	compression, sizeImage   uint32
	xPerMeter, yPerMeter     int32
	colorsUsed, colorsImport uint32
	colors                   [1]uint32
}

// captureScreen copies the screen area as top-down BGRA with opaque alpha.
func captureScreen(area rect, rasterOp uintptr) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, h := area.width(), area.height()
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	if bmp == 0 {
		return nil, errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	ok, _, _ := procBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(area.Left), uintptr(area.Top), rasterOp)
	procSelectObject.Call(mem, old)
	if ok == 0 {
		return nil, errors.New("BitBlt failed")
	}
	info := bitmapInfo{width: w, height: -h, planes: 1, bitCount: 32}
	info.size = uint32(unsafe.Offsetof(info.colors))
	pixels := make([]byte, int(w)*int(h)*4)
	rows, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), dibRGBColors)
	if int32(rows) != h {
		return nil, errors.New("GetDIBits failed")
	}
	for i := 3; i < len(pixels); i += 4 {
		pixels[i] = 255
	}
	return pixels, nil
}

// recognizeLines reads text off a BGRA image; tests may swap the engine.
var recognizeLines = recognize

// ocrLanguage is the recognizer tried first: the game's language (item
// names in English unless the game runs in another language); without that
// language pack the Windows display language's is used.
var ocrLanguage = "en-US"

// SetOCRLanguage picks the recognizer for the game's language (a BCP-47 tag
// such as "de-DE"; "" for English).
func SetOCRLanguage(tag string) {
	if tag == "" {
		tag = "en-US"
	}
	ocrLanguage = tag
}

// recognize runs Windows' recognizer on a BGRA image.
func recognize(pixels []byte, w, h int) ([]OcrLine, error) {
	return recognizeWithLanguage(pixels, w, h, ocrLanguage, true)
}

func recognizeWithLanguage(pixels []byte, w, h int, lang string, fallback bool) ([]OcrLine, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if int32(r) >= 0 {
		defer procRoUninitialize.Call()
	} else if uint32(r) != rpcEChangedMode {
		return nil, fmt.Errorf("RoInitialize: 0x%08x", uint32(r))
	}

	engine, err := ocrEngine(lang, fallback)
	if err != nil {
		return nil, err
	}
	defer engine.release()

	crypto, err := activationFactory("Windows.Security.Cryptography.CryptographicBuffer", &iidCryptoBufferStatics)
	if err != nil {
		return nil, err
	}
	defer crypto.release()
	var buffer *comObject
	if err := crypto.call(vtableBufferFromByteArray, uintptr(len(pixels)), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&buffer))); err != nil {
		return nil, err
	}
	defer buffer.release()

	bitmaps, err := activationFactory("Windows.Graphics.Imaging.SoftwareBitmap", &iidSoftwareBitmapStatics)
	if err != nil {
		return nil, err
	}
	defer bitmaps.release()
	var bitmap *comObject
	if err := bitmaps.call(vtableBitmapFromBuffer, uintptr(unsafe.Pointer(buffer)), bitmapPixelFormatBgra8, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&bitmap))); err != nil {
		return nil, err
	}
	defer bitmap.release()

	var op *comObject
	if err := engine.call(vtableEngineRecognize, uintptr(unsafe.Pointer(bitmap)), uintptr(unsafe.Pointer(&op))); err != nil {
		return nil, err
	}
	defer op.release()
	if err := await(op); err != nil {
		return nil, err
	}
	var result *comObject
	if err := op.call(vtableAsyncGetResults, uintptr(unsafe.Pointer(&result))); err != nil {
		return nil, err
	}
	defer result.release()
	lines, err := resultLines(result)
	if err != nil {
		return nil, err
	}
	if angle := textAngle(result); angle != 0 {
		unrotate(lines, angle, float64(w)/2, float64(h)/2)
	}
	return lines, nil
}

// recognizeRGBA reads text off a picture.
func recognizeRGBA(img *image.RGBA) ([]OcrLine, error) {
	return recognizeRGBAWith(img, recognizeLines)
}

// ReadEnglishImage uses the installed English pack independently of the game language.
func ReadEnglishImage(img *image.RGBA) ([]OcrLine, error) {
	return recognizeRGBAWith(img, func(p []byte, w, h int) ([]OcrLine, error) {
		return recognizeWithLanguage(p, w, h, "en-US", false)
	})
}

// StashTitle reads only the panel heading, with the game's own recognizer.
// The stash watcher never changes the language of another screen read.
func StashTitle(img *image.RGBA, lang string) bool {
	tag := OCRTags[lang]
	if tag == "" {
		tag = "en-US"
	}
	lines, _ := recognizeRGBAWith(img, func(p []byte, w, h int) ([]OcrLine, error) { return recognizeWithLanguage(p, w, h, tag, true) })
	for _, line := range lines {
		switch strings.ToLower(strings.Join(strings.Fields(line.Text), "")) {
		case "stash", "guildstash", "보관함", "길드보관함", "창고", "倉庫", "公會倉庫", "тайник", "сундук", "zula":
			return true
		}
	}
	return false
}

func recognizeRGBAWith(img *image.RGBA, read func([]byte, int, int) ([]OcrLine, error)) ([]OcrLine, error) {
	b := img.Bounds()
	if b.Empty() {
		return nil, nil
	}
	pixels := make([]byte, b.Dx()*b.Dy()*4)
	for y := 0; y < b.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+b.Dx()*4]
		out := pixels[y*b.Dx()*4:]
		for i := 0; i+3 < len(row); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = row[i+2], row[i+1], row[i], 255
		}
	}
	return read(pixels, b.Dx(), b.Dy())
}

// textAngle is the slant the recognizer found in the text and straightened
// before reading, in degrees clockwise; 0 when none.
func textAngle(result *comObject) float64 {
	var ref *comObject
	if result.call(vtableResultTextAngle, uintptr(unsafe.Pointer(&ref))) != nil || ref == nil {
		return 0
	}
	defer ref.release()
	var v float64
	if ref.call(vtableReferenceValue, uintptr(unsafe.Pointer(&v))) != nil {
		return 0
	}
	return v
}

func ocrTagForms(tag string) []string {
	forms := []string{tag}
	if tag == "zh-TW" {
		// The Traditional Chinese recognizer takes rows that end alike for
		// vertical text ("3x 神聖石" over "2x 神聖石" read "聖 聖 聖"); the
		// Simplified one reads the same rows across, Traditional characters
		// included, so it goes first when Windows has it.
		forms = []string{"zh-Hans-CN", "zh-CN", "zh-Hans", tag, "zh-Hant-TW", "zh-Hant"}
	}
	if i := strings.IndexByte(tag, '-'); i > 0 {
		forms = append(forms, tag[:i])
	}
	return forms
}

// OCRLanguageInstalled tells whether Windows has the recognizer of a
// language (a tag of OCRTags).
func OCRLanguageInstalled(tag string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if int32(r) >= 0 {
		defer procRoUninitialize.Call()
	} else if uint32(r) != rpcEChangedMode {
		return false
	}
	engine, err := ocrEngine(tag, false)
	if err != nil {
		return false
	}
	engine.release()
	return true
}

func ocrEngine(lang string, fallback bool) (*comObject, error) {
	statics, err := activationFactory("Windows.Media.Ocr.OcrEngine", &iidOcrEngineStatics)
	if err != nil {
		return nil, err
	}
	defer statics.release()
	var engine *comObject
	if languages, err := activationFactory("Windows.Globalization.Language", &iidLanguageFactory); err == nil {
		// Windows lists some packs by the bare language ("ja", "ru") or with
		// the script ("zh-Hant-TW"): the full tag first, then those.
		for _, name := range ocrTagForms(lang) {
			tag, _ := newHString(name)
			var language *comObject
			if languages.call(vtableLanguageCreate, uintptr(tag), uintptr(unsafe.Pointer(&language))) == nil && language != nil {
				_ = statics.call(vtableStaticsTryCreate, uintptr(unsafe.Pointer(language)), uintptr(unsafe.Pointer(&engine)))
				language.release()
			}
			tag.free()
			if engine != nil {
				break
			}
		}
		languages.release()
	}
	if engine == nil && !fallback {
		return nil, errOcrUnavailable
	}
	if engine == nil {
		_ = statics.call(vtableStaticsUserProfile, uintptr(unsafe.Pointer(&engine)))
	}
	if engine == nil {
		return nil, errOcrUnavailable
	}
	return engine, nil
}

func await(op *comObject) error {
	var info *comObject
	if err := op.call(vtableQueryInterface, uintptr(unsafe.Pointer(&iidAsyncInfo)), uintptr(unsafe.Pointer(&info))); err != nil {
		return err
	}
	defer info.release()
	deadline := time.Now().Add(recognizeTimeout)
	for {
		var status uint32
		if err := info.call(vtableAsyncInfoStatus, uintptr(unsafe.Pointer(&status))); err != nil {
			return err
		}
		switch {
		case status == asyncStatusCompleted:
			return nil
		case status != asyncStatusStarted:
			return fmt.Errorf("ocr ended with status %d", status)
		case time.Now().After(deadline):
			return errors.New("ocr timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type winrtRect struct{ x, y, w, h float32 }

func resultLines(result *comObject) ([]OcrLine, error) {
	var lines *comObject
	if err := result.call(vtableResultLines, uintptr(unsafe.Pointer(&lines))); err != nil {
		return nil, err
	}
	defer lines.release()
	var n uint32
	if err := lines.call(vtableVectorSize, uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	out := make([]OcrLine, 0, n)
	for i := uint32(0); i < n; i++ {
		var line *comObject
		if lines.call(vtableVectorGetAt, uintptr(i), uintptr(unsafe.Pointer(&line))) != nil || line == nil {
			continue
		}
		var text hstring
		_ = line.call(vtableLineText, uintptr(unsafe.Pointer(&text)))
		entry := OcrLine{Text: text.String()}
		text.free()
		entry.X, entry.Y, entry.W, entry.H, entry.TextRight = lineBox(line)
		line.release()
		out = append(out, entry)
	}
	return out, nil
}

// lineBox is the union of the line's word boxes.
// lineBox is the box around a line's words, and the right edge of its last
// word of two letters or digits (a scrollbar's edge can come out as a
// trailing ")" or "I").
func lineBox(line *comObject) (x, y, w, h, textRight float64) {
	var words *comObject
	if line.call(vtableLineWords, uintptr(unsafe.Pointer(&words))) != nil || words == nil {
		return
	}
	defer words.release()
	var n uint32
	_ = words.call(vtableVectorSize, uintptr(unsafe.Pointer(&n)))
	first := true
	var x2, y2 float64
	for i := uint32(0); i < n; i++ {
		var word *comObject
		if words.call(vtableVectorGetAt, uintptr(i), uintptr(unsafe.Pointer(&word))) != nil || word == nil {
			continue
		}
		var r winrtRect
		err := word.call(vtableWordRect, uintptr(unsafe.Pointer(&r)))
		var text hstring
		if err == nil && word.call(vtableWordText, uintptr(unsafe.Pointer(&text))) == nil {
			if isRealWord(text.String()) {
				textRight = max(textRight, float64(r.x+r.w))
			}
			text.free()
		}
		word.release()
		if err != nil {
			continue
		}
		left, top, right, bottom := float64(r.x), float64(r.y), float64(r.x+r.w), float64(r.y+r.h)
		if first {
			x, y, x2, y2, first = left, top, right, bottom, false
			continue
		}
		x, y = min(x, left), min(y, top)
		x2, y2 = max(x2, right), max(y2, bottom)
	}
	if textRight == 0 {
		textRight = x2
	}
	return x, y, x2 - x, y2 - y, textRight
}

// runePanelWidths are the shares of the game's width read for the Runeshape
// panel, which keeps to the left (at 4K its rows end at 28%). The recognizer
// is not steady: it now and then returns nothing at all for an image it
// reads at a slightly different size, or drops a row, so several widths are
// read and their rows merged (two were not always enough for Japanese).
var runePanelWidths = []float64{0.5, 0.6, 0.7}

// ReadGamePanels captures the left of the game window once and reads it for
// the Well of Souls window, which stays within that part even centred, and
// failing that for Expedition's Runeshape Combinations panel. It returns the
// client area's place on the screen. No panel on screen is no error: the
// result comes back empty.
func ReadGamePanels(hwnd uintptr, currencyNames []string) (GamePanels, image.Rectangle, error) {
	if hwnd == 0 {
		return GamePanels{}, image.Rectangle{}, errors.New("game window not found")
	}
	area, ok := clientRect(hwnd)
	if !ok || area.width() <= 0 || area.height() <= 0 {
		return GamePanels{}, image.Rectangle{}, errors.New("game window has no area")
	}
	client := image.Rect(int(area.Left), int(area.Top), int(area.Right), int(area.Bottom))
	w, h := int(area.width()), int(area.height())
	captured := int(float64(w) * runePanelWidths[len(runePanelWidths)-1])
	shot := area
	shot.Right = shot.Left + int32(captured)
	pixels, err := captureScreen(shot, srcCopy)
	if err != nil {
		return GamePanels{}, client, err
	}
	panels, err := readGamePanels(pixels, captured, w, h, currencyNames)
	return panels, client, err
}

func readGamePanels(pixels []byte, captured, w, h int, currencyNames []string) (GamePanels, error) {
	widest, err := recognizeLines(pixels, captured, h)
	if err != nil {
		return GamePanels{}, err
	}
	well, ok := FindWellOfSouls(widest, float64(w))
	if !ok {
		// The title without its button: the button's bold text is not read
		// at every size (Traditional Chinese at 4K), so it is looked for
		// again in the window alone, smaller and larger.
		if title, found := wellTitle(widest); found {
			button, found := readWellButton(pixels, captured, h, title, float64(w))
			if !found {
				button, found = wellButtonAt(widest, title, float64(w), float64(h))
			}
			if found {
				widest = append(slices.Clone(widest), button)
				well, ok = FindWellOfSouls(widest, float64(w))
			}
		}
	}
	if ok {
		if ocrLanguage != "en-US" && len(well.Options) > 0 {
			well = rereadWell(pixels, captured, h, well, widest, float64(w))
		}
		return GamePanels{Well: well, IsWell: true}, nil
	}
	rows, err := readRunePanelWith(pixels, captured, w, h, currencyNames, widest)
	return GamePanels{Runes: rows}, err
}

// wellWindowDown is how far the window's button is below its title, in
// heights of the game's picture (0.5 measured), with room to spare.
const wellWindowDown = 0.58

// readWellButton looks for the window's button under its title in the
// window's own part of the picture, read smaller and larger.
func readWellButton(pixels []byte, captured, h int, title OcrLine, width float64) (OcrLine, bool) {
	cx := title.X + title.W/2
	x0, x1 := max(0, int(cx-0.2*width)), min(captured, int(cx+0.2*width))
	y0, y1 := max(0, int(title.Y+title.H)), min(h, int(title.Y+wellWindowDown*float64(h)))
	if x1-x0 < 16 || y1-y0 < 16 {
		return OcrLine{}, false
	}
	crop := cropPixels(pixels, captured, x0, y0, x1, y1)
	for _, scale := range []float64{0.75, 1.5} {
		scaled, sw, sh := scaleBGRA(crop, x1-x0, scale)
		if scaled == nil {
			continue
		}
		lines, err := recognizeLines(scaled, sw, sh)
		if err != nil {
			continue
		}
		for _, l := range lines {
			if isWellButton(l.Text) {
				l.X, l.Y, l.W, l.H = l.X/scale+float64(x0), l.Y/scale+float64(y0), l.W/scale, l.H/scale
				return l, true
			}
		}
	}
	return OcrLine{}, false
}

// wellRereadScales are the sizes the modifiers are read at again. One read
// is not enough outside English: at 4K the French recognizer drops a line's
// number at one size and place and reads it at another, and the Korean one
// reads "17%" as "170%" now and then.
var wellRereadScales = []float64{1.5, 2, 1.25}

// rereadWell reads the offered modifiers again, at other sizes and with the
// underlines of their keywords painted over (see eraseUnderlines); English
// reads well as it is. Every read that finds the same number of modifiers
// adds its text of each to the modifier's Reads.
func rereadWell(pixels []byte, captured, h int, well WellPanel, lines []OcrLine, width float64) WellPanel {
	x0, x1 := max(0, int(well.mid-0.2*width)), min(captured, int(well.mid+0.2*width))
	y0, y1 := max(0, int(well.top)), min(h, int(well.bottom))
	if x1-x0 < 16 || y1-y0 < 16 {
		return well
	}
	crop := slices.Clone(cropPixels(pixels, captured, x0, y0, x1, y1))
	var inside []OcrLine
	for _, l := range well.offered(lines, width) {
		l.X, l.Y = l.X-float64(x0), l.Y-float64(y0)
		inside = append(inside, l)
	}
	eraseUnderlines(crop, x1-x0, inside)
	for i := range well.Options {
		well.Options[i].Reads = []string{well.Options[i].Text}
	}
	for _, scale := range wellRereadScales {
		scaled, sw, sh := scaleBGRA(crop, x1-x0, scale)
		if scaled == nil {
			continue
		}
		again, err := recognizeLines(scaled, sw, sh)
		if err != nil {
			continue
		}
		for i, l := range again {
			again[i].X, again[i].Y = l.X/scale+float64(x0), l.Y/scale+float64(y0)
			again[i].W, again[i].H = l.W/scale, l.H/scale
		}
		options := wellOptions(well.offered(again, width))
		if len(options) != len(well.Options) {
			continue
		}
		for i, o := range options {
			first := &well.Options[i]
			first.Reads = append(first.Reads, o.Text)
			// A word the first read dropped makes its box too small.
			right, bottom := max(first.X+first.W, o.X+o.W), max(first.Y+first.H, o.Y+o.H)
			first.X, first.Y = min(first.X, o.X), min(first.Y, o.Y)
			first.W, first.H = right-first.X, bottom-first.Y
			well.Right = max(well.Right, right+first.LineH/2)
		}
	}
	return well
}

// readRunePanel reads the panel off the captured left part of the game
// (captured pixels wide; w×h is the whole client area).
func readRunePanel(pixels []byte, captured, w, h int, currencyNames []string) ([]RuneRow, error) {
	return readRunePanelWith(pixels, captured, w, h, currencyNames, nil)
}

// readRunePanelWith is readRunePanel with the lines of the whole captured
// part already read (nil when not).
func readRunePanelWith(pixels []byte, captured, w, h int, currencyNames []string, widest []OcrLine) ([]RuneRow, error) {
	names := nameKeys(currencyNames)
	var rows []RuneRow
	for _, share := range runePanelWidths {
		width := min(captured, int(float64(w)*share))
		lines := widest
		if width != captured || widest == nil {
			var err error
			if lines, err = recognizeLines(cropPixels(pixels, captured, 0, 0, width, h), width, h); err != nil {
				return nil, err
			}
		}
		if found, ok := FindRunePanel(lines, currencyNames); ok {
			rows = mergeRunePanels(rows, found)
		}
	}
	for i := range rows {
		if rows[i].CountRead && rows[i].Name != "" {
			continue
		}
		for _, b := range recountBoxes(rows[i], rows) {
			x0, y0, x1, y1 := b[0], b[1], min(b[2], captured), min(b[3], h)
			if x1-x0 < 8 || y1-y0 < 8 {
				continue
			}
			if lines, err := recognizeLines(cropPixels(pixels, captured, x0, y0, x1, y1), x1-x0, y1-y0); err == nil {
				if recountFrom(&rows[i], lines, names); rows[i].CountRead && rows[i].Name != "" {
					break
				}
			}
		}
	}
	return rows, nil
}

// cropPixels copies a rectangle out of top-down BGRA pixels of the given
// width.
func cropPixels(pixels []byte, width, x0, y0, x1, y1 int) []byte {
	if x0 == 0 && y0 == 0 && x1 == width && y1*width*4 == len(pixels) {
		return pixels
	}
	out := make([]byte, 0, (x1-x0)*(y1-y0)*4)
	for y := y0; y < y1; y++ {
		out = append(out, pixels[(y*width+x0)*4:(y*width+x1)*4]...)
	}
	return out
}
