; ─────────────────────────────────────────────────────────────
; Volo Desktop — NSIS Installer Custom Options
;
; Adds an optional "Install Volo AI" checkbox to the installer.
; When ticked, the installer downloads Ollama and pulls the Gemma 2B model.
; Unticked: Volo installs without AI; chat can be enabled later
; (the app offers to install Ollama from Settings).
;
; Silent installs (/S) skip the page and install AI unless /NOAI is passed.
; Uses only standard NSIS plugins (nsDialogs, nsExec) and curl.exe, which
; ships with Windows 10 1803+.
; ─────────────────────────────────────────────────────────────

!include nsDialogs.nsh
!include LogicLib.nsh
!include FileFunc.nsh

; Only declared in the installer pass: the separate uninstaller pass never uses
; them and electron-builder treats NSIS warnings as errors.
!ifndef BUILD_UNINSTALLER
  Var VoloAiCheckbox
  Var VoloAiChecked
!endif

!macro customInit
  ; Default: install AI. Overridden by the checkbox page or /NOAI.
  StrCpy $VoloAiChecked ${BST_CHECKED}
  ${GetParameters} $R0
  ${GetOptions} $R0 "/NOAI" $R1
  ${IfNot} ${Errors}
    StrCpy $VoloAiChecked ${BST_UNCHECKED}
  ${EndIf}
!macroend

!macro customWelcomePage
  !insertmacro MUI_PAGE_WELCOME

  Function VoloAiPageCreate
    !insertmacro MUI_HEADER_TEXT "Volo AI (optional)" "Chat with your browsing history using a local AI model."
    nsDialogs::Create 1018
    Pop $0
    ${If} $0 == error
      Abort
    ${EndIf}

    ${NSD_CreateCheckbox} 0 0 100% 12u "Install Volo AI (recommended)"
    Pop $VoloAiCheckbox
    ${If} $VoloAiChecked == ${BST_CHECKED}
      ${NSD_Check} $VoloAiCheckbox
    ${EndIf}

    ${NSD_CreateLabel} 12u 16u 95% 48u "Downloads Ollama and the Gemma 2B model (about 2 GB, needs an internet connection) so you can ask questions about your browsing history. Everything runs on your PC - nothing leaves your machine.$\r$\n$\r$\nYou can skip this and enable AI later from Volo's Settings."
    Pop $0

    nsDialogs::Show
  FunctionEnd

  Function VoloAiPageLeave
    ${NSD_GetState} $VoloAiCheckbox $VoloAiChecked
  FunctionEnd

  Page custom VoloAiPageCreate VoloAiPageLeave
!macroend

!macro customInstall
  ${If} $VoloAiChecked != ${BST_CHECKED}
    DetailPrint "Skipping Volo AI (not selected)."
    Goto volo_ai_done
  ${EndIf}

  ; ── Step 1: Check if Ollama is already installed ──
  IfFileExists "$LOCALAPPDATA\Programs\Ollama\ollama.exe" volo_ollama_exists 0

  ; ── Step 2: Download Ollama installer ──
  DetailPrint "Downloading Volo AI engine (Ollama)..."
  nsExec::ExecToLog 'curl.exe -L -f -sS -o "$TEMP\OllamaSetup.exe" https://ollama.com/download/OllamaSetup.exe'
  Pop $0
  ${If} $0 != 0
    DetailPrint "Download failed (code $0). Volo AI can be enabled later from Settings."
    Goto volo_ai_done
  ${EndIf}

  ; ── Step 3: Run Ollama installer silently ──
  DetailPrint "Installing Ollama..."
  ExecWait '"$TEMP\OllamaSetup.exe" /VERYSILENT /NORESTART /SUPPRESSMSGBOXES' $0
  Delete "$TEMP\OllamaSetup.exe"
  ${If} $0 != 0
    DetailPrint "Ollama installer returned code $0. Continuing..."
  ${EndIf}

  volo_ollama_exists:
  DetailPrint "Ollama is installed."

  ; ── Step 4: Give the Ollama server a moment, then pull Gemma 2B ──
  Sleep 5000
  DetailPrint "Downloading AI model (Gemma 2B, ~1.6 GB). This can take a few minutes..."
  nsExec::ExecToLog '"$LOCALAPPDATA\Programs\Ollama\ollama.exe" pull gemma2:2b'
  Pop $0
  ${If} $0 != 0
    DetailPrint "Model download returned code $0. Volo will retry on first launch."
  ${Else}
    DetailPrint "AI model ready."
  ${EndIf}

  volo_ai_done:
!macroend

!macro customUnInstall
  ; Don't remove Ollama — user may use it independently.
  MessageBox MB_OK "Note: Ollama and AI models are not removed. Uninstall Ollama separately from Settings > Apps if desired." /SD IDOK
!macroend
