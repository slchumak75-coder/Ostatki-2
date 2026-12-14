const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,copied=[],skuWrites=[];
w.scrollTo=()=>{};w.setInterval=()=>1;
Object.defineProperty(w.navigator,'clipboard',{configurable:true,value:{writeText:async t=>{copied.push(t);}}});
const items=[
 {excelRow:8,sku:'ART-1',barcode:'0460001234567',name:'Товар',warehouse:'Мир',group:'Группа',supplier:'Поставщик',closingStock:0,sumSalesLast12M:5,salesSegment:3,purchasePrice:2,monthlySales:[],autoOrderQty:4,finalOrderQty:4},
 {excelRow:9,sku:'ART-2',barcode:'',name:'Товар 2',warehouse:'Мир',group:'Группа',supplier:'Поставщик',closingStock:7,sumSalesLast12M:5,salesSegment:3,purchasePrice:2,monthlySales:[],autoOrderQty:2,finalOrderQty:2},
];
const report={fileName:'Т.xlsx',items,params:{},periods:[],warehouses:[{warehouse:'Мир',totalItems:2,zeroStockItems:1,overstockItems:0,overstockCost:0}],suppliers:[{supplier:'Поставщик',warehouse:'Мир',totalItems:2,orderItems:2,totalOrderQty:6,totalOrderCost:12}],groups:[]};
w.fetch=async(path,options={})=>{
 if(path==='api/properties')return {ok:true,json:async()=>({properties:{},etalonLoaded:false})};
 if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
 if(path==='api/orders/sent-marks')return {ok:true,json:async()=>({sent:[]})};
 if(path==='api/sku-override'){
  const request=JSON.parse(options.body);skuWrites.push(request);
  const item=items.find(it=>it.excelRow===request.excelRow);
  item.sku=request.sku;item.barcode=request.barcode;
  return {ok:true,json:async()=>({report:JSON.parse(JSON.stringify(report))})};
 }
 return {ok:true,json:async()=>({report})};
};
w.eval(fs.readFileSync('internal/server/web/app.js','utf8'));
const tick=(ms=90)=>new Promise(r=>setTimeout(r,ms));
function clipboardEvent(type,text=''){
 const event=new w.Event(type,{bubbles:true,cancelable:true});
 Object.defineProperty(event,'clipboardData',{value:{
  getData:kind=>kind==='text/plain'?text:'',
  setData:(kind,value)=>{if(kind==='text/plain')event.copiedText=value;},
 }});
 return event;
}
(async()=>{try{
 await tick();await tick();
 // Б80: ячейка артикула содержит два независимых текстовых значения.
 const cell=d.querySelector('tr[data-row="8"] td.sku-cell');
 assert.ok(cell,'ячейка артикула отрисована');
 assert.equal(cell.querySelector('.sku-main').textContent,'ART-1','артикул сверху');
 assert.equal(cell.querySelector('.sku-barcode').textContent,'0460001234567','штрихкод снизу');
 assert.equal(cell.getAttribute('tabindex'),'0','ячейка доступна с клавиатуры');
 const css=fs.readFileSync('internal/server/web/styles.css','utf8');
 assert.match(css,/\.sku-cell \.sku-main\s*\{\s*display: block;\s*font-size: 10\.5px;/,'артикул чуть мельче, верхнее поле');
 assert.match(css,/\.sku-cell \.sku-barcode\s*\{\s*display: block;\s*font-size: 8px;/,'штрихкод шрифтом как «Группа» (8px)');
 assert.match(css,/\*\s*\{[^}]*user-select:\s*text\s*!important;/s,'текст всего интерфейса можно выделять и копировать');
 // Клик по артикулу/штрихкоду сохраняет копирование отдельных значений.
 const row9=d.querySelector('tr[data-row="9"]');
 assert.ok(!row9.classList.contains('selected-row'));
 row9.querySelector('.sku-main').click();await tick();
 assert.deepEqual(copied,['ART-2'],'клик по артикулу копирует артикул');
 assert.ok(!row9.classList.contains('selected-row'),'клик по артикулу не выбирает строку');
 assert.match(d.getElementById('toast').textContent,/Артикул скопирован/);
 cell.querySelector('.sku-barcode').click();await tick();
 assert.deepEqual(copied,['ART-2','0460001234567'],'клик по штрихкоду копирует штрихкод');
 assert.match(d.getElementById('toast').textContent,/Штрихкод скопирован/);
 const beforeEmptyBarcode=copied.length;
 row9.querySelector('.sku-barcode').click();await tick();
 assert.equal(copied.length,beforeEmptyBarcode,'пустой штрихкод не копируется');
 // Ctrl+C при фокусе на ячейке копирует пару, разделённую табуляцией.
 cell.click();
 const copyKey=new w.KeyboardEvent('keydown',{key:'c',ctrlKey:true,bubbles:true,cancelable:true});
 cell.dispatchEvent(copyKey);await tick();
 assert.equal(copyKey.defaultPrevented,true,'Ctrl+C для ячейки перехвачен');
 assert.deepEqual(copied,['ART-2','0460001234567','ART-1\t0460001234567'],'Ctrl+C копирует артикул и штрихкод вместе');
 // Нативное событие copy (например, из контекстного меню) использует тот же формат.
 const nativeCopy=clipboardEvent('copy');
 cell.dispatchEvent(nativeCopy);
 assert.equal(nativeCopy.defaultPrevented,true);
 assert.equal(nativeCopy.copiedText,'ART-1\t0460001234567');
 // Вставка TSV-пары отправляет оба поля на сервер, где обновляется запись ведомости.
 const row9Cell=row9.querySelector('.sku-cell');
 const paste=clipboardEvent('paste','NEW-ART\t0000123000456');
 row9Cell.dispatchEvent(paste);await tick(180);
 assert.equal(paste.defaultPrevented,true,'вставка в ячейку обрабатывается программой');
 assert.deepEqual(skuWrites,[{workbookId:0,excelRow:9,sku:'NEW-ART',barcode:'0000123000456'}],'на сервер отправляется пара с номером строки');
 assert.equal(items[1].sku,'NEW-ART','отчёт обновлён после подтверждения сервера');
 assert.equal(items[1].barcode,'0000123000456','штрихкод обновлён после подтверждения сервера');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-main').textContent,'NEW-ART','новый артикул отрисован');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-barcode').textContent,'0000123000456','новый штрихкод отрисован');
 assert.match(d.getElementById('toast').textContent,/Артикул и штрихкод обновлены/);
 // Обычный одиночный текст заменяет артикул, не стирая существующий штрихкод.
 const singlePaste=clipboardEvent('paste','SINGLE-ART');
 d.querySelector('tr[data-row="9"] .sku-cell').dispatchEvent(singlePaste);await tick(180);
 assert.deepEqual(skuWrites[1],{workbookId:0,excelRow:9,sku:'SINGLE-ART',barcode:'0000123000456'});
 assert.equal(items[1].barcode,'0000123000456');
 // Б80: розовый овал нулей.
 assert.ok(css.includes('#itemsTable .qty-input.zero-order-hl { background: #fceff3;'),'бледно-розовый овал #fceff3');
 console.log('BATCH-80: selectable UI text, individual copy, full SKU/barcode copy-paste, pink zero oval: OK');
}catch(e){console.error(e);process.exitCode=1;}finally{w.close();}})();
