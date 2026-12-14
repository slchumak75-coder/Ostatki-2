//go:build windows

package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	updateKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procAllocUpdateConsole     = updateKernel32.NewProc("AllocConsole")
	procGetUpdateStdHandle     = updateKernel32.NewProc("GetStdHandle")
	procFreeUpdateConsole      = updateKernel32.NewProc("FreeConsole")
)

const (
	updateStdInputHandle  = uintptr(0xFFFFFFF6) // (DWORD)-10
	updateStdOutputHandle = uintptr(0xFFFFFFF5) // (DWORD)-11
	updateStdErrorHandle  = uintptr(0xFFFFFFF4) // (DWORD)-12
)

// Батч-83: самообновление заменой EXE. Запущенная программа не может
// перезаписать сама себя, поэтому ставится помощник на PowerShell:
// ждёт завершения текущего процесса, копирует новый EXE поверх текущего
// и запускает программу снова.
// Б87: помощник — ВИДИМОЕ окно «Обновление программы» с шагами на экране
// (раньше был скрытым: при сбое пользователь видел только закрывшуюся
// программу и старую версию при запуске). При неудаче окно не закрывается,
// а показывает причину; успех/неудача пишутся и в журнал
// %TEMP%\ostatki_update.log, при неудаче — ещё заметка на рабочий стол.
// Скрипт пишется с UTF-8 BOM, иначе PowerShell 5.1 читает его как ANSI
// и русские строки превращаются в «кракозябры».
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// attachUpdateConsole allocates a console for this GUI process and explicitly
// wires its standard handles into PowerShell. os/exec otherwise sends child
// stdout/stderr to NUL when Cmd.Stdout/Cmd.Stderr are nil, producing an empty
// blue console even though the update script is running.
func attachUpdateConsole(cmd *exec.Cmd) ([]*os.File, bool, error) {
	allocated, _, _ := procAllocUpdateConsole.Call()
	createdConsole := allocated != 0

	standard := []struct {
		handle uintptr
		name   string
	}{
		{updateStdInputHandle, "update-stdin"},
		{updateStdOutputHandle, "update-stdout"},
		{updateStdErrorHandle, "update-stderr"},
	}
	files := make([]*os.File, 0, len(standard))
	for _, item := range standard {
		handle, _, _ := procGetUpdateStdHandle.Call(item.handle)
		if handle == 0 || handle == ^uintptr(0) {
			for _, file := range files {
				_ = file.Close()
			}
			if createdConsole {
				procFreeUpdateConsole.Call()
			}
			return nil, false, fmt.Errorf("не удалось получить дескриптор консоли %s", item.name)
		}
		file := os.NewFile(handle, item.name)
		if file == nil {
			for _, opened := range files {
				_ = opened.Close()
			}
			if createdConsole {
				procFreeUpdateConsole.Call()
			}
			return nil, false, fmt.Errorf("не удалось подключить дескриптор консоли %s", item.name)
		}
		files = append(files, file)
	}

	cmd.Stdin = files[0]
	cmd.Stdout = files[1]
	cmd.Stderr = files[2]
	return files, createdConsole, nil
}

func closeUpdateConsoleFiles(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}

func stageSelfUpdate(srcPath, exePath string, pid int) error {
	lines := []string{
		"$ErrorActionPreference = 'SilentlyContinue'",
		"$Host.UI.RawUI.WindowTitle = 'Обновление программы Остатки 2'",
		"$src = " + psQuote(srcPath),
		"$dst = " + psQuote(exePath),
		"$log = Join-Path $env:TEMP 'ostatki_update.log'",
		"function Note($t) { try { Add-Content -LiteralPath $log -Value ((Get-Date -Format 'yyyy-MM-dd HH:mm:ss') + ' ' + $t) -Encoding UTF8 } catch {} }",
		"function Fail($t) { Note ('FAIL: ' + $t); Write-Host ''; Write-Host ('Обновление не удалось: ' + $t) -ForegroundColor Red; Write-Host 'Что делать: закройте все окна программы и повторите обновление. Если папка установки недоступна для записи — запустите Setup новой версии и выберите папку пользователя.'; try { Set-Content -LiteralPath (Join-Path ([Environment]::GetFolderPath('Desktop')) 'Обновление программы не удалось.txt') -Value ('Обновление программы «Остатки 2» не удалось: ' + $t + '. Подробности: %TEMP%\\ostatki_update.log') -Encoding UTF8 } catch {}; Read-Host 'Нажмите Enter, чтобы закрыть это окно'; Remove-Item -LiteralPath $PSCommandPath -Force; exit 1 }",
		"Write-Host 'Программа обновляется…' -ForegroundColor Cyan",
		"Write-Host ''",
		"Write-Host ('Файл новой версии: ' + $src)",
		"Write-Host ('Обновляемая программа: ' + $dst)",
		"Write-Host ''",
		"Note ('update start: ' + $src + ' -> ' + $dst)",
		"if (-not (Test-Path -LiteralPath $src)) { Fail 'файл новой версии не найден (возможно, его удалили или переместили из Загрузок)' }",
		"Write-Host 'Шаг 1 из 3. Закрываем все окна программы…'",
		"$targetFullPath = [System.IO.Path]::GetFullPath($dst)",
		"$targetProcessName = [System.IO.Path]::GetFileNameWithoutExtension($dst)",
		"function GetTargetProcesses { @(Get-Process -Name $targetProcessName -ErrorAction SilentlyContinue | Where-Object { try { $_.Path -and ([System.IO.Path]::GetFullPath($_.Path) -ieq $targetFullPath) } catch { $false } }) }",
		"$remaining = @(GetTargetProcesses)",
		"for ($i = 0; $i -lt 120 -and $remaining.Count -gt 0; $i++) {",
		"  if (($i % 10) -eq 0) { Write-Host ('Ожидаем закрытия процессов, PID: ' + (($remaining | ForEach-Object { $_.Id }) -join ', ')) }",
		"  Start-Sleep -Seconds 1",
		"  $remaining = @(GetTargetProcesses)",
		"}",
		"if ($remaining.Count -gt 0) { Fail ('не закрылись экземпляры программы (PID: ' + (($remaining | ForEach-Object { $_.Id }) -join ', ') + '). Закройте их и повторите обновление') }",
		"Start-Sleep -Milliseconds 500",
		"Note 'all target processes exited'",
		"Write-Host 'Шаг 2 из 3. Ставим новую версию…'",
		"$ok = $false",
		"$copyError = ''",
		"for ($i = 0; $i -lt 45 -and -not $ok; $i++) {",
		"  try { Copy-Item -LiteralPath $src -Destination $dst -Force -ErrorAction Stop; $ok = $true } catch { $copyError = $_.Exception.Message; Start-Sleep -Seconds 1 }",
		"}",
		"if (-not $ok) { Fail ('не удалось заменить файл программы. Последняя ошибка Windows: ' + $copyError + '. Закройте все окна программы либо выберите пользовательскую папку через установщик Setup') }",
		"if ((Get-Item -LiteralPath $dst).Length -ne (Get-Item -LiteralPath $src).Length) { Fail 'новый файл записался не полностью' }",
		"Note 'replaced OK'",
		"Write-Host 'Шаг 3 из 3. Запускаем новую версию…'",
		"Start-Process -FilePath $dst",
		"Start-Sleep -Seconds 3",
		"$running = Get-Process | Where-Object { $_.Path -eq $dst }",
		"if (-not $running) { Start-Process -FilePath $dst; Start-Sleep -Seconds 2 }",
		"Note 'started'",
		"Write-Host ''",
		"Write-Host 'Готово! Открылось окно новой версии программы.' -ForegroundColor Green",
		"Write-Host 'Это окно закроется само через несколько секунд.'",
		"Start-Sleep -Seconds 4",
		"Remove-Item -LiteralPath $PSCommandPath -Force",
		"",
	}
	scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("ostatki_update_%d.ps1", pid))
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.Join(lines, "\r\n"))...)
	if err := os.WriteFile(scriptPath, content, 0o600); err != nil {
		return err
	}
	// Видимое окно обновления: без -WindowStyle Hidden (батч-87).
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
	consoleFiles, createdConsole, err := attachUpdateConsole(cmd)
	if err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("не удалось открыть окно обновления: %w", err)
	}
	if err := cmd.Start(); err != nil {
		closeUpdateConsoleFiles(consoleFiles)
		if createdConsole {
			procFreeUpdateConsole.Call()
		}
		_ = os.Remove(scriptPath)
		return err
	}
	closeUpdateConsoleFiles(consoleFiles)
	return nil
}

// Батч-83: выбран файл установщика (…_Setup.exe) — просто запускаем его,
// программа закроется штатно, дальше работает мастер установки.
func launchUpdateInstaller(path string) error {
	cmd := exec.Command(path)
	return cmd.Start()
}
