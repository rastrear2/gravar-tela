; Instalador do Gravar Tela para Windows. Montado pelo empacotar-windows.sh:
;   makensis -DVERSAO=1.1.0 -DORIGEM=<pasta com os arquivos> -DSAIDA=<.exe> instalador.nsi
; Instala só para quem está usando (sem pedir administrador), em
; %LOCALAPPDATA%\Programs\Gravar Tela, como os programas modernos.

Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel user

!include "MUI2.nsh"

Name "Gravar Tela"
OutFile "${SAIDA}"
InstallDir "$LOCALAPPDATA\Programs\Gravar Tela"
BrandingText "Gravar Tela ${VERSAO} · código aberto (GPL-3.0)"

VIProductVersion "${VERSAO}.0"
VIAddVersionKey /LANG=1046 "ProductName" "Gravar Tela"
VIAddVersionKey /LANG=1046 "FileDescription" "Instalador do Gravar Tela"
VIAddVersionKey /LANG=1046 "FileVersion" "${VERSAO}"
VIAddVersionKey /LANG=1046 "ProductVersion" "${VERSAO}"
VIAddVersionKey /LANG=1046 "LegalCopyright" "GPL-3.0"

!define CHAVE "Software\Microsoft\Windows\CurrentVersion\Uninstall\GravarTela"
!define MUI_ICON "${ORIGEM}\gravar-tela.ico"
!define MUI_UNICON "${ORIGEM}\gravar-tela.ico"
!define MUI_ABORTWARNING

!define MUI_WELCOMEPAGE_TITLE "Gravar Tela"
!define MUI_WELCOMEPAGE_TEXT "Grava a tela do computador, com ou sem o som do microfone, e com a sua webcam num círculo no canto, para vídeos explicativos.$\r$\n$\r$\nAntes de começar aparece uma contagem 3, 2, 1, e os vídeos ficam na pasta Vídeos › Gravar Tela.$\r$\n$\r$\nClique em Avançar para continuar."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "Pronto!"
!define MUI_FINISHPAGE_TEXT "O Gravar Tela fica perto do relógio, no canto da barra de tarefas (o ícone redondo). Se não aparecer, clique na setinha ^ ao lado do relógio.$\r$\n$\r$\nClique no ícone para gravar, e de novo em Parar e salvar."
!define MUI_FINISHPAGE_RUN "$INSTDIR\GravarTela.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Abrir o Gravar Tela agora"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "PortugueseBR"

; Trocar os arquivos com o programa aberto falharia, e no meio de uma gravação
; perderia o vídeo: pede para sair pelo menu, que salva antes de fechar.
!macro EsperarFechar
  espera:
    nsExec::ExecToStack 'cmd /c tasklist /FI "IMAGENAME eq GravarTela.exe" /NH | find /I "GravarTela.exe"'
    Pop $0
    Pop $1
    StrCmp $0 "0" 0 livre
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "O Gravar Tela está aberto.$\r$\n$\r$\nClique no ícone dele perto do relógio e escolha Sair (se estiver gravando, o vídeo é salvo). Depois clique em Repetir." IDRETRY espera
    Abort
  livre:
!macroend

Function .onInit
  !insertmacro EsperarFechar
FunctionEnd

Function un.onInit
  !insertmacro EsperarFechar
FunctionEnd

Section "Gravar Tela" SecPrograma
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "${ORIGEM}\GravarTela.exe"
  File "${ORIGEM}\ffmpeg.exe"
  File "${ORIGEM}\gravar-tela.ico"
  File "${ORIGEM}\LICENSE.txt"
  File "${ORIGEM}\LICENSE-ffmpeg.txt"
  WriteUninstaller "$INSTDIR\Desinstalar.exe"
  CreateShortcut "$SMPROGRAMS\Gravar Tela.lnk" "$INSTDIR\GravarTela.exe" "" "$INSTDIR\gravar-tela.ico"

  WriteRegStr HKCU "${CHAVE}" "DisplayName" "Gravar Tela"
  WriteRegStr HKCU "${CHAVE}" "DisplayVersion" "${VERSAO}"
  WriteRegStr HKCU "${CHAVE}" "Publisher" "Gravar Tela (código aberto)"
  WriteRegStr HKCU "${CHAVE}" "DisplayIcon" "$INSTDIR\gravar-tela.ico"
  WriteRegStr HKCU "${CHAVE}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${CHAVE}" "UninstallString" '"$INSTDIR\Desinstalar.exe"'
  WriteRegDWORD HKCU "${CHAVE}" "NoModify" 1
  WriteRegDWORD HKCU "${CHAVE}" "NoRepair" 1
  WriteRegDWORD HKCU "${CHAVE}" "EstimatedSize" 115000
SectionEnd

Section "Atalho na Área de Trabalho" SecMesa
  CreateShortcut "$DESKTOP\Gravar Tela.lnk" "$INSTDIR\GravarTela.exe" "" "$INSTDIR\gravar-tela.ico"
SectionEnd

Section /o "Abrir junto com o Windows" SecIniciar
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "GravarTela" '"$INSTDIR\GravarTela.exe"'
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecPrograma} "O programa e o ffmpeg, que faz a gravação."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMesa} "Um atalho na Área de Trabalho."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecIniciar} "O ícone já aparece perto do relógio quando o computador liga."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; Os vídeos gravados (Vídeos › Gravar Tela) ficam: são da pessoa.
Section "Uninstall"
  Delete "$INSTDIR\GravarTela.exe"
  Delete "$INSTDIR\ffmpeg.exe"
  Delete "$INSTDIR\gravar-tela.ico"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\LICENSE-ffmpeg.txt"
  Delete "$INSTDIR\Desinstalar.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Gravar Tela.lnk"
  Delete "$DESKTOP\Gravar Tela.lnk"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "GravarTela"
  DeleteRegKey HKCU "${CHAVE}"
SectionEnd
