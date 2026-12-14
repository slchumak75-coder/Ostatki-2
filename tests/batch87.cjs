const fs=require('node:fs'),assert=require('node:assert/strict');
// Б87: помощник обновления показывает ход работы; стандартные потоки
// PowerShell направлены в консоль, чтобы окно не оставалось пустым.
const upd=fs.readFileSync('internal/server/update_windows.go','utf8');
assert.ok(!upd.includes('"-WindowStyle", "Hidden"'),'Б87: помощник обновления запускается видимым окном');
assert.ok(upd.includes('AllocConsole')&&upd.includes('GetStdHandle'),'Б87: для GUI-процесса создаётся консоль обновления');
assert.ok(upd.includes('cmd.Stdout = files[1]')&&upd.includes('cmd.Stderr = files[2]'),'Б87: вывод PowerShell направлен в видимую консоль, а не в NUL');
assert.ok(upd.includes('GetTargetProcesses')&&upd.includes('Get-Process -Name'),'Б87: помощник ждёт завершения всех экземпляров установленной программы, а не только текущего PID');
assert.ok(upd.includes('$copyError = $_.Exception.Message'),'Б87: журнал содержит конкретную ошибку Windows при замене EXE');
assert.ok(upd.includes('Программа обновляется…'),'Б87: на экране видно, что программа обновляется');
assert.ok(upd.includes('Шаг 1 из 3')&&upd.includes('Шаг 2 из 3')&&upd.includes('Шаг 3 из 3'),'Б87: шаги обновления на экране');
assert.ok(upd.includes('Read-Host'),'Б87: при сбое окно ждёт пользователя с причиной');
assert.ok(upd.includes('0xEF, 0xBB, 0xBF'),'Б87: скрипт с UTF-8 BOM — русские строки не «кракозябры»');
assert.ok(upd.includes('Get-Item -LiteralPath $dst').valueOf(),'Б87: проверка, что новый файл записался полностью');
console.log('BATCH-87: visible updater window contracts: OK');
