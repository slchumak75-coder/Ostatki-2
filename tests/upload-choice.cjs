// Dropdown menus for the header actions.
const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const tick=()=>new Promise(r=>setTimeout(r,35));
(async()=>{
 const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
 const w=dom.window,d=w.document;
 w.scrollTo=()=>{};w.setInterval=()=>1;
 w.fetch=async()=>({ok:true,json:async()=>({hasWorkbook:false,properties:{},widths:{}})});
 w.eval(fs.readFileSync('internal/server/web/app.js','utf8'));
 await tick();
 let workbookPickers=0,orderPickers=0,templatePickers=0,basePickers=0;
 d.getElementById('fileInput').click=()=>{workbookPickers++;};
 d.getElementById('orderImportInput').click=()=>{orderPickers++;};
 d.getElementById('etalonFileInput').click=()=>{templatePickers++;};
 d.getElementById('stockBaseFileInput').click=()=>{basePickers++;};
 const loadMenu=d.getElementById('loadMenu'),paramsMenu=d.getElementById('parametersMenu');
 const loadButton=d.getElementById('btnLoadMenu'),paramsButton=d.getElementById('btnToggleAdvanced');
 const openParamsMenu=()=>{paramsButton.click();assert.ok(!paramsMenu.classList.contains('hidden'),'One click opens the settings menu');};
 assert.ok(loadMenu.classList.contains('hidden'),'Load menu starts closed');
 assert.equal(d.getElementById('uploadChoiceModal'),null,'The old upload-choice dialog is removed');
 assert.equal(d.getElementById('adminNoticeModal'),null,'The obsolete administrator notice is removed');
 assert.equal(d.getElementById('btnLoadJournal'),null,'The load-journal action is removed');
 assert.equal(d.getElementById('savePathJournal'),null,'The journal folder control is removed from the UI');
 assert.equal(d.getElementById('btnPickJournalDir'),null,'The journal folder picker is removed from the UI');
 loadButton.click();
 assert.ok(!loadMenu.classList.contains('hidden'),'Load menu opens from its trigger');
 assert.equal(loadButton.getAttribute('aria-expanded'),'true');
 assert.deepEqual([...loadMenu.querySelectorAll('[role="menuitem"]')].map(b=>b.textContent.trim()),[
  'Загрузить новую ведомость','Загрузить сохранённую ведомость','Загрузить заказ','Загрузить шаблон','Загрузить базу','Очистить ведомость'
 ],'Load actions and the clear action appear vertically in the same menu');
 d.getElementById('btnUpload').click();
 assert.equal(workbookPickers,1,'New statement action opens the workbook picker directly');
 assert.ok(loadMenu.classList.contains('hidden'),'Selecting a load action closes the menu');
 assert.equal(loadButton.getAttribute('aria-expanded'),'false');

 loadButton.click();d.getElementById('btnImportOrder').click();
 assert.equal(orderPickers,1,'Load order action opens its file picker');
 loadButton.click();d.getElementById('btnLoadEtalon').click();
 assert.equal(templatePickers,1,'Load template action opens its file picker');
 loadButton.click();d.getElementById('btnUploadStockBase').click();
 assert.equal(basePickers,1,'Load base action opens its file picker');
 loadButton.click();d.getElementById('btnClearDatabase').click();
 assert.ok(loadMenu.classList.contains('hidden'),'Choosing Clear closes the Load menu');
 assert.ok(!d.getElementById('clearConfirmModal').classList.contains('hidden'),'Clear still opens its existing confirmation');
 d.getElementById('btnClearSaveCancel').click();
 assert.equal(d.activeElement.id,'btnLoadMenu','Cancel returns focus to the menu trigger');
 loadButton.click();d.getElementById('btnLoadSavedDb').click();await tick();
 assert.ok(!d.getElementById('savedDbModal').classList.contains('hidden'),'Saved statement action opens its picker dialog');
 d.getElementById('btnCloseSavedDbModal').click();

 loadButton.click();openParamsMenu();
 assert.ok(loadMenu.classList.contains('hidden'),'Opening Parameters closes Load');
 assert.ok(!paramsMenu.classList.contains('hidden'),'Parameters menu opens from its trigger');
 assert.equal(loadButton.getAttribute('aria-expanded'),'false');
 assert.equal(paramsButton.getAttribute('aria-expanded'),'true');
 assert.deepEqual([...paramsMenu.querySelectorAll('button[role^="menuitem"]')].map(b=>b.textContent.trim()),[
  'Сохранить настройки','12 месяцев','Сохранить шаблон Номенклатуры','Выгрузить шаблон номенклатуры',
  'Сравнить с шаблоном','Задвоенный товар','Неактуальный товар','Указать путь сохранения',
  'Выгрузить неликвиды','Неликвиды 0','Настройка почты','Обновление','Конфигурация'
 ],'All thirteen requested settings actions are present in order');
 d.getElementById('btnSales12').click();
 assert.equal(d.getElementById('btnSales12').getAttribute('aria-pressed'),'false','12 months remains an interactive toggle');
 assert.ok(paramsMenu.classList.contains('hidden'),'Selecting a setting closes the menu');
 openParamsMenu();d.getElementById('btnConfigurePanel').click();
 assert.ok(d.getElementById('paramsPanel').classList.contains('hidden')===false,'Configuration reveals its panel');
 assert.ok(d.getElementById('paramsBody').classList.contains('hidden')===false,'Configuration reveals planning controls');
 assert.ok(paramsMenu.classList.contains('hidden'));
 openParamsMenu();
 assert.ok(!paramsMenu.classList.contains('hidden'),'Parameters trigger continues to control only its dropdown');
 d.body.dispatchEvent(new w.MouseEvent('click',{bubbles:true}));
 assert.ok(paramsMenu.classList.contains('hidden'),'Outside click closes a dropdown');
 openParamsMenu();
 paramsMenu.dispatchEvent(new w.KeyboardEvent('keydown',{key:'Escape',bubbles:true}));
 assert.ok(paramsMenu.classList.contains('hidden'),'Escape closes an open menu');
 assert.equal(d.activeElement.id,'btnToggleAdvanced','Escape restores focus to its trigger');

 const css=fs.readFileSync('internal/server/web/styles.css','utf8');
 assert.match(css,/\.header-dropdown\s*\{[^}]*flex-direction:\s*column/s,'Menus are vertical');
 assert.match(css,/\.topbar-actions \.header-dropdown > \.btn\s*\{[^}]*width:\s*100%/s,'Menu actions fill the dropdown width');
 assert.match(css,/#parametersMenu\s*\{[^}]*right:\s*0/s,'Parameters menu aligns to its trigger side');
 assert.equal(d.querySelector('#itemsTable thead th[data-col="journal"]'),null,'Journal column header is removed');
 assert.equal(d.querySelector('#tableBody .journal-cell'),null,'Journal cells are not rendered');
 console.log('Header load/settings dropdown menus passed');
 dom.window.close();
})().catch(e=>{console.error(e);process.exitCode=1;});
