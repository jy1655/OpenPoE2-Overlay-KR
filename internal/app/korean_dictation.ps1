# Windows PowerShell 5.1, .NET Framework and the in-process SAPI recognizer.
# Only the installed Korean engine and the default microphone are used.
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object Text.UTF8Encoding($false)
Add-Type -ReferencedAssemblies Microsoft.CSharp,System.Windows.Forms -TypeDefinition @"
using System;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;

public static class KoreanDictation {
    // _ISpeechRecoContextEvents, DISPID_SRCERecognition and DISPID_SRCEEndStream (sapi.h).
    private delegate void Recognition(int stream, object position, int type, object result);
    private delegate void EndStream(int stream, object position, bool released);

    private static dynamic Create(string progId) {
        return Activator.CreateInstance(Type.GetTypeFromProgID(progId, true));
    }

    private static dynamic KoreanToken() {
        foreach (string branch in new[] { "Speech", "Speech_OneCore" }) {
            dynamic category = Create("SAPI.SpObjectTokenCategory");
            try {
                category.SetId(@"HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\" + branch + @"\Recognizers", false);
            } catch (COMException) {
                continue; // The optional category may be absent.
            }
            dynamic tokens = category.EnumerateTokens("Language=412", "");
            if (tokens.Count > 0) return tokens.Item(0);
        }
        return null;
    }

    public static int Run() {
        dynamic token = KoreanToken();
        if (token == null) return 10;
        dynamic recognizer = Create("SAPI.SpInprocRecognizer");
        recognizer.Recognizer = token;
        recognizer.AudioInputStream = Create("SAPI.SpMMAudioIn");
        dynamic context = recognizer.CreateRecoContext();
        dynamic grammar = context.CreateGrammar(1);
        grammar.DictationLoad("", 0);
        bool ended = false;
        var events = new Guid("7B8FCB42-0E9D-4f00-A048-7B04D6179D3D");
        Recognition recognized = delegate(int stream, object position, int type, object value) {
            dynamic result = value;
            Console.WriteLine("TEXT " + result.PhraseInfo.GetText());
        };
        EndStream end = delegate(int stream, object position, bool released) { ended = true; };
        ComEventsHelper.Combine((object)context, events, 7, recognized);
        ComEventsHelper.Combine((object)context, events, 2, end);
        grammar.DictationSetState(1);
        Console.WriteLine("READY");
        Task<string> stop = Task.Run(() => Console.ReadLine());
        var timer = Stopwatch.StartNew();
        while (!stop.IsCompleted && !ended && timer.Elapsed.TotalSeconds < 60) {
            Application.DoEvents();
            Thread.Sleep(25);
        }
        // SPRST_INACTIVE closes the audio device and flushes the last phrase.
        recognizer.State = 0;
        timer.Restart();
        while (!ended && timer.Elapsed.TotalSeconds < 3) {
            Application.DoEvents();
            Thread.Sleep(25);
        }
        Application.DoEvents();
        return 0;
    }
}
"@
exit [KoreanDictation]::Run()
