const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const html=fs.readFileSync('internal/server/web/index.html','utf8'),js=fs.readFileSync('internal/server/web/app.js','utf8');
const tick=()=>new Promise(r=>setTimeout(r,50));
async function run(){
 const dom=new JSDOM(html,{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});const w=dom.window,d=w.document,timers=[],calls=[];
 const RealDate=w.Date;let now=new RealDate(2026,9,25,23,59,58).getTime(),fail=false;
  w.Date=class extends RealDate{constructor(...args){super(...(args.length?args:[now]));}static now(){return now;}};
 w.setInterval=(cb,ms)=>{timers.push({cb,ms});return timers.length;};w.scrollTo=()=>{};
 const reference={etalonLoaded:true,etalonProperties:{},etalonSavedAt:'2026-10-25T12:00:00Z',etalonFileName:'Шаблон.xlsx',properties:{}};
 w.fetch=async(path,options={})=>{calls.push(path);if(path==='api/etalon/import')return {ok:!fail,json:async()=>fail?{error:'Ошибка файла'}:reference};if(path==='api/properties')return {ok:true,json:async()=>reference};if(path==='api/workbook/check')return {ok:true,json:async()=>({fileName:'Ведомость.xlsx',first:'01.01.2026',last:'31.12.2026',items:2,warehouses:['Склад'],duplicates:0,noPrices:0})};return {ok:true,json:async()=>({hasWorkbook:false,properties:{},widths:{}})};};
 w.eval(js);
 const loadMenu=d.getElementById('loadMenu'),loadButton=d.getElementById('btnLoadMenu');
 const locked=()=>{for(const id of ['btnUpload','btnLoadSavedDb']){const b=d.getElementById(id);assert.equal(b.disabled,false,'Buttons must open without a reference');assert.equal(b.classList.contains('workbook-ready'),true,'Buttons stay green without a fresh reference');assert.equal(b.classList.contains('workbook-locked'),false);}};
 const ready=()=>{for(const id of ['btnUpload','btnLoadSavedDb']){const b=d.getElementById(id);assert.equal(b.disabled,false);assert.equal(b.classList.contains('workbook-ready'),true);assert.equal(b.classList.contains('workbook-locked'),false);}};
 const dialogVisible=()=>!d.getElementById('safetyDialog').classList.contains('hidden');
 const confirmDialog=async yes=>{assert.ok(dialogVisible(),'Confirmation dialog must be visible');d.getElementById(yes?'safetyDialogYes':'safetyDialogNo').click();await tick();};
 let fileDialogs=0,templateDialogs=0;
 d.getElementById('fileInput').click=()=>{fileDialogs++;};
 d.getElementById('etalonFileInput').click=()=>{templateDialogs++;};
 const chooseLoadAction=async id=>{loadButton.click();assert.ok(!loadMenu.classList.contains('hidden'));d.getElementById(id).click();await tick();assert.ok(loadMenu.classList.contains('hidden'),'Choosing an action closes the load menu');};
 const importTemplate=async()=>{const input=d.getElementById('etalonFileInput');Object.defineProperty(input,'files',{configurable:true,value:[new w.File(['ref'],'Шаблон.xlsx')]});input.dispatchEvent(new w.Event('change'));await tick();if(dialogVisible())await confirmDialog(true);};
 try{
  locked();await tick();locked(); // Stored reference alone is insufficient: hint only, buttons stay usable.
  await chooseLoadAction('btnLoadSavedDb');
  assert.ok(!d.getElementById('savedDbModal').classList.contains('hidden'),'Saved statement dialog opens without a reference');
  d.getElementById('btnCloseSavedDbModal').click();await tick();

  // A fresh workbook action immediately opens its file picker; it does not preflight until a file is chosen.
  await chooseLoadAction('btnUpload');
  assert.equal(fileDialogs,1,'New statement action opens the workbook picker');
  assert.equal(templateDialogs,0);
  assert.ok(!calls.includes('api/workbook/check'));

  // Loading a template is a separate menu action and never opens the workbook picker automatically.
  await chooseLoadAction('btnLoadEtalon');
  assert.equal(templateDialogs,1,'Template picker opens from the load menu');
  await importTemplate();
  assert.equal(fileDialogs,1,'Template import must not auto-open the workbook picker');
  ready();
  await chooseLoadAction('btnUpload');
  assert.equal(fileDialogs,2);ready();

  // Midnight: freshness hint flips back, but workbook actions stay available.
  now+=4000;timers.find(t=>t.ms===1000).cb();locked();
  now-=4000;w.dispatchEvent(new w.Event('focus'));locked(); // Clock rollback cannot fake freshness.
  now+=86400000;locked();
  const input=d.getElementById('fileInput');Object.defineProperty(input,'files',{configurable:true,value:[new w.File(['db'],'Ведомость.xlsx')]});input.dispatchEvent(new w.Event('change'));await tick();
  await confirmDialog(true);await tick();
  assert.ok(calls.includes('api/workbook/check'),'Workbook check must run without a fresh reference');
  assert.ok(calls.includes('api/upload'),'Workbook upload must run without a fresh reference');
  locked();

  // Cancelling a native file picker never queues a second, unrelated picker.
  d.getElementById('etalonFileInput').dispatchEvent(new w.Event('cancel'));await tick();
  assert.equal(fileDialogs,2);
  await chooseLoadAction('btnLoadEtalon');assert.equal(templateDialogs,2);
  d.getElementById('etalonFileInput').dispatchEvent(new w.Event('cancel'));await tick();
  assert.equal(fileDialogs,2,'Cancelling the template picker must not open the workbook picker');

  const callsBeforeCancel=calls.length;
  loadButton.click();
  loadMenu.dispatchEvent(new w.KeyboardEvent('keydown',{key:'Escape',bubbles:true}));await tick();
  assert.ok(loadMenu.classList.contains('hidden'),'Escape closes the dropdown');
  assert.equal(fileDialogs,2);assert.equal(templateDialogs,2);
  assert.equal(calls.length,callsBeforeCancel,'Closing a menu without selecting an action does not probe the workbook');
  loadButton.click();d.body.dispatchEvent(new w.MouseEvent('click',{bubbles:true}));await tick();
  assert.ok(loadMenu.classList.contains('hidden'),'Outside click closes the dropdown');
  assert.equal(calls.length,callsBeforeCancel);
 }finally{w.close();}
}
(async()=>{await run();await run();console.log('New-session, failed import, successful import, midnight, clock rollback and always-available workbook gate passed');})().catch(e=>{console.error(e);process.exitCode=1;});
