package pob

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"poe2filter/internal/datapack"
)

//go:embed lua/*.lua
var scripts embed.FS

type host struct {
	dll   *windows.LazyDLL
	state uintptr
}

func newHost() (*host, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	dll := windows.NewLazyDLL(filepath.Join(cwd, "lua51.dll"))
	for _, name := range []string{"luaL_newstate", "luaL_openlibs", "lua_close", "luaL_loadbuffer", "lua_pcall", "lua_tolstring", "lua_settop", "lua_getfield", "lua_pushlstring"} {
		if err := dll.NewProc(name).Find(); err != nil {
			return nil, err
		}
	}
	h := &host{dll: dll}
	h.state, _, _ = dll.NewProc("luaL_newstate").Call()
	if h.state == 0 {
		return nil, fmt.Errorf("Lua initialization failed")
	}
	h.call("luaL_openlibs")
	for _, name := range []string{"bootstrap", "_SimpleGraphic.def", "HeadlessWrapper", "compare"} {
		data, err := scripts.ReadFile("lua/" + name + ".lua")
		if err != nil {
			h.close()
			return nil, err
		}
		// Lua's file loader skips a leading interpreter directive.
		src := string(datapack.Bytes("internal/pob/lua/"+name+".lua", data))
		if strings.HasPrefix(src, "#") {
			_, src, _ = strings.Cut(src, "\n")
		}
		label, _ := windows.BytePtrFromString("@" + name + ".lua")
		code := h.call("luaL_loadbuffer", uintptr(unsafe.Pointer(unsafe.StringData(src))), uintptr(len(src)), uintptr(unsafe.Pointer(label)))
		if code == 0 {
			code = h.call("lua_pcall", 0, 0, 0)
		}
		if code != 0 {
			err := fmt.Errorf("%s", h.top())
			h.close()
			return nil, err
		}
	}
	return h, nil
}

//go:uintptrescapes
func (h *host) call(name string, args ...uintptr) uintptr {
	r, _, _ := h.dll.NewProc(name).Call(append([]uintptr{h.state}, args...)...)
	return r
}
func (h *host) close() { h.call("lua_close") }

var copyMemory = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")

func (h *host) top() string {
	var size uintptr
	p := h.call("lua_tolstring", ^uintptr(0), uintptr(unsafe.Pointer(&size)))
	if size == 0 || size > 16<<20 {
		return "invalid Lua response"
	}
	b := make([]byte, size)
	copyMemory.Call(uintptr(unsafe.Pointer(&b[0])), p, size)
	return string(b)
}

// LUA_GLOBALSINDEX in the Lua 5.1 ABI is -10002.
const luaGlobalsIndex = ^uintptr(10001)

func (h *host) invoke(name string, args ...string) (string, error) {
	defer h.call("lua_settop", 0)
	key, _ := windows.BytePtrFromString(name)
	h.call("lua_getfield", luaGlobalsIndex, uintptr(unsafe.Pointer(key)))
	for _, arg := range args {
		h.call("lua_pushlstring", uintptr(unsafe.Pointer(unsafe.StringData(arg))), uintptr(len(arg)))
	}
	if h.call("lua_pcall", uintptr(len(args)), 1, 0) != 0 {
		return "", fmt.Errorf("%s", h.top())
	}
	return h.top(), nil
}
