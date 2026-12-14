const {JSDOM}=require('jsdom');
const fs=require('node:fs'),assert=require('node:assert/strict');
const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,skuWrites=[];
w.scrollTo=()=>{};w.setInterval=()=>1;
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
 // Каждая ячейка показывает кнопки действий при наведении.
 const sourceCell=d.querySelector('tr[data-row="8"] td.sku-cell');
 const targetCell=d.querySelector('tr[data-row="9"] td.sku-cell');
 assert.ok(sourceCell,'исходная ячейка артикула отрисована');
 assert.ok(targetCell,'целевая ячейка артикула отрисована');
 assert.equal(sourceCell.querySelector('.sku-main').textContent,'ART-1','артикул сверху');
 assert.equal(sourceCell.querySelector('.sku-barcode').textContent,'0460001234567','штрихкод снизу');
 assert.equal(sourceCell.getAttribute('tabindex'),'0','ячейка доступна с клавиатуры');
 assert.equal(d.querySelector('input.name-edit-input').getAttribute('title'),null,'не показывается лишнее окно о редактировании и Ctrl+C/Ctrl+V');
 assert.match(sourceCell.title,/Наведите курсор.*«Копировать».*«Вставить»/,'подсказка описывает наведение и кнопки в ячейках');
 assert.equal(d.getElementById('btnCopySkuPair'),null,'отдельной панели копирования нет');
 assert.equal(d.getElementById('btnPasteSkuPair'),null,'вставка доступна только кнопкой в целевой ячейке');
 const copyButton=sourceCell.querySelector('[data-sku-action="copy"]');
 const pasteButton=targetCell.querySelector('[data-sku-action="paste"]');
 assert.equal(copyButton.textContent,'Копировать');
 assert.equal(pasteButton.textContent,'Вставить');
 assert.equal(pasteButton.disabled,true,'вставить нельзя до копирования исходной пары');
 const css=fs.readFileSync('internal/server/web/styles.css','utf8');
 assert.match(css,/\.sku-cell:hover \.sku-cell-actions\s*\{\s*display: grid;/,'кнопки появляются при наведении на ячейку');
 assert.match(css,/\.sku-cell \.sku-main\s*\{\s*display: block;\s*font-size: 10\.5px;/,'артикул чуть мельче, верхнее поле');
 assert.match(css,/\.sku-cell \.sku-barcode\s*\{\s*display: block;\s*font-size: 8px;/,'штрихкод шрифтом как «Группа» (8px)');
 assert.match(css,/\*\s*\{[^}]*user-select:\s*text\s*!important;/s,'текст всего интерфейса можно выделять');
 assert.match(css,/\.sku-cell\s*\{[^}]*user-select:\s*text\s*!important;/s,'текст в ячейке артикула можно выделить');

 // Сценарий пользователя: навёлся на исходную ячейку, нажал «Копировать»;
 // навёлся на целевую ячейку, нажал «Вставить».
 const hover=cell=>cell.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true,relatedTarget:d.body}));
 hover(sourceCell);
 sourceCell.click();await tick();
 assert.deepEqual(skuWrites,[],'обычный клик по ячейке не копирует и не меняет данные');
 copyButton.click();await tick();
 assert.equal(pasteButton.disabled,false,'после копирования кнопка «Вставить» доступна в другой ячейке');
 hover(targetCell);
 pasteButton.click();await tick(180);
 assert.deepEqual(skuWrites,[{workbookId:0,excelRow:9,sku:'ART-1',barcode:'0460001234567'}],'кнопка вставки отправляет целую пару в строку назначения');
 assert.equal(items[1].sku,'ART-1','артикул перезаписан в модели программы');
 assert.equal(items[1].barcode,'0460001234567','штрихкод перезаписан в модели программы');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-main').textContent,'ART-1','новый артикул сразу отрисован');
 assert.equal(d.querySelector('tr[data-row="9"] .sku-barcode').textContent,'0460001234567','штрихкод с ведущим нулём сразу отрисован');
 assert.equal(d.querySelector('tr[data-row="9"] [data-sku-action="paste"]').disabled,false,'скопированную пару можно вставлять в следующие ячейки');
 assert.match(d.getElementById('toast').textContent,/Артикул и штрихкод обновлены/);

 // Обычный выделенный текст интерфейса остаётся копируемым отдельно от переноса пары.
 const selection=w.getSelection();
 const label=d.getElementById('brandVersion');
 const range=d.createRange();range.selectNodeContents(label);selection.removeAllRanges();selection.addRange(range);
 const labelCopy=clipboardEvent('copy');d.dispatchEvent(labelCopy);
 assert.equal(labelCopy.defaultPrevented,true,'выделенный текст интерфейса копируется');
 assert.equal(labelCopy.copiedText,label.textContent,'копируется выбранный текст, не значение другой SKU-ячейки');
 selection.removeAllRanges();

 // Б80: розовый овал нулей.
 assert.ok(css.includes('#itemsTable .qty-input.zero-order-hl { background: #fceff3;'),'бледно-розовый овал #fceff3');
 console.log('BATCH-80: hover cell buttons copy/paste full SKU+barcode pair and overwrite app data: OK');
}catch(e){console.error(e);process.exitCode=1;}finally{w.close();}})();
