const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const assert=require('node:assert/strict');

const dom=new JSDOM(fs.readFileSync('internal/server/web/index.html','utf8'),{url:'http://app.test',runScripts:'outside-only',pretendToBeVisual:true});
const w=dom.window,d=w.document,calls=[];
w.scrollTo=()=>{};
w.setInterval=()=>1;
const items=[
  {
    excelRow:8,sku:'001',barcode:'0460001234567',warehouse:'Склад Мир',group:'Кабели',name:'Кабель медный силовой 3х2,5',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:9,sku:'OTHER-1',barcode:'0460007654321',warehouse:'Склад Мир',group:'Кабели',name:'Кабель другой компании',closingStock:0,
    supplier:'ООО Другой поставщик',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:10,
  },
  {
    excelRow:10,sku:'MISSING-PIPE',barcode:'',warehouse:'Склад Мир',group:'Трубы',name:'Труба медная гофрированная 20 мм',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
  {
    excelRow:11,sku:'009',barcode:'',warehouse:'Склад Мир',group:'Ключи',name:'Совсем другое название без текстового совпадения',closingStock:0,
    supplier:'ООО "ТД Комплект"',sumSalesLast12M:5,salesSegment:3,monthlySales:[],autoOrderQty:0,finalOrderQty:0,purchasePrice:20,
  },
];
const report={fileName:'Тест.xlsx',items,periods:[],params:{},warehouses:[],groups:[],suppliers:[],totalItems:4,overstockItemsCount:0};
let activeCatalogFileName='previous-base.xlsx';
const catalog=[
  {id:1,name:'Кабель медный силовой 3х2,5',vendorCode:'001',priceWholesale:10,warehouseAll:'0',available:false},
  {id:2,name:'Кабель медный силовой 3х1,5',vendorCode:'009',priceWholesale:13.4,warehouseAll:'3',available:true},
  {id:3,name:'Кабель медный силовой 3х2,5',vendorCode:'000',priceWholesale:9,warehouseAll:'0',available:false},
  {id:4,name:'Труба медная 20 мм',vendorCode:'ALT-PIPE',priceWholesale:22,warehouseAll:'3',available:true},
];
w.fetch=async(path,options={})=>{
  calls.push({path,options});
  if(path==='api/stock-base/status')return {ok:true,json:async()=>({loaded:true,fileName:activeCatalogFileName})};
  if(path==='api/stock-base/catalog')return {ok:true,json:async()=>({items:catalog,fileName:activeCatalogFileName})};
  if(path==='api/stock-base/upload'){
    assert.equal(options.method,'POST');
    assert.ok(options.body instanceof w.FormData,'base upload uses browser multipart form data');
    activeCatalogFileName=options.body.get('file').name;
    return {ok:true,json:async()=>({items:catalog.length,fileName:activeCatalogFileName})};
  }
  if(path==='api/stock-base/replace'){
    const request=JSON.parse(options.body);
    assert.deepEqual(request,{excelRow:8,catalogId:2});
    const updated={...report,items:report.items.map(item=>item.excelRow===8?{...item,name:catalog[1].name,sku:catalog[1].vendorCode,barcode:'',purchasePrice:catalog[1].priceWholesale}:item)};
    return {ok:true,json:async()=>({report:updated})};
  }
  if(path==='api/properties')return {ok:true,json:async()=>({properties:{},markStocks:{},nomenclature:{}})};
  if(path==='api/column-widths')return {ok:true,json:async()=>({widths:{}})};
  if(path==='api/state')return {ok:true,json:async()=>({report})};
  return {ok:true,json:async()=>({})};
};
const source=fs.readFileSync('internal/server/web/app.js','utf8').replace('  bootstrap();',`  window.__stockBase={state,toggleStockBaseMode,uploadStockBaseFile,stockBaseSuggestions,reconcileStockBaseAgainstReport,syncStockSearchControls};bootstrap();`);
w.eval(source);
const wait=()=>new Promise(resolve=>setTimeout(resolve,60));

(async()=>{
  try{
    await wait();
    const {state,toggleStockBaseMode,reconcileStockBaseAgainstReport,stockBaseSuggestions,syncStockSearchControls}=w.__stockBase;
    const waitForReconcile=async()=>{
      const deadline=Date.now()+3000;
      while(state.stockBaseReconciling){if(Date.now()>deadline)throw new Error('Timed out waiting for stock-base reconciliation');await new Promise(resolve=>setTimeout(resolve,10));}
    };
    const baseButton=d.getElementById('btnStockBaseMode');
    const otherButton=d.getElementById('btnStockSearchMode');
    const uploadButton=d.getElementById('btnUploadStockBase');
    assert.equal(baseButton.textContent,'База');
    assert.equal(baseButton.previousElementSibling,otherButton,'«База» sits immediately to the right of «Другой склад»');
    assert.equal(uploadButton.parentElement,d.getElementById('loadMenu'),'the base-upload control lives in the Load dropdown');
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload action keeps its label after a base is saved');
    assert.match(uploadButton.title,/previous-base\.xlsx/,'the loaded base filename is available in the button tooltip');
    const baseStatus=d.getElementById('stockBaseStatus');
    assert.equal(baseStatus.previousElementSibling.id,'safetyStatus','the separate base status follows the saved-reference status');
    assert.equal(baseStatus.textContent,'База сохранена');
    assert.ok(baseStatus.classList.contains('stock-base-status-saved'));
    assert.equal(uploadButton.classList.contains('stock-base-loaded'),false,'the upload button no longer carries the loaded state');
    state.stockBaseUploading=true;syncStockSearchControls();
    assert.equal(uploadButton.textContent,'Загрузить базу','the upload label remains constant while the file is transferring');
    assert.equal(baseStatus.textContent,'Загрузка базы…','transfer progress is shown in the separate header status');
    state.stockBaseUploading=false;syncStockSearchControls();
    assert.equal(baseStatus.textContent,'База сохранена');
    const modeControls=d.querySelector('.stock-mode-controls');
    assert.ok(modeControls,'warehouse mode controls remain a shared semantic group');
    assert.equal(d.querySelector('.stock-mode-switch'),null,'the old joined mode switch is removed');
    assert.equal(d.getElementById('stockBaseFileInput').accept.includes('.xlsx'),true);
    const css=fs.readFileSync('internal/server/web/styles.css','utf8');
    assert.match(css,/\.tabs-bar-left\s*\{[^}]*flex-wrap:\s*wrap/s,'toolbar controls wrap instead of overlapping at narrow widths');
    assert.match(css,/\.stock-mode-controls\s*\{[^}]*gap:\s*6px/s,'warehouse mode buttons are visually separated');

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true);
    assert.ok(otherButton.disabled,'the warehouse hint mode is disabled while base mode is active');
    const originalReport=state.report;
    const syntheticItems=Array.from({length:512},(_,index)=>({
      excelRow:1000+index,sku:`SYN-${index}`,name:`ЭкспериментальныйКлюч${index%32}`,
      supplier:'ООО "ТД Комплект"',
    }));
    syntheticItems.push({excelRow:9999,sku:'OTHER',name:'Позиция другого поставщика',supplier:'ООО Другой'});
    state.stockBaseMatchCache.clear();
    state.report={...originalReport,items:syntheticItems};
    let reconciliationYielded=false;
    const uiTimer=setTimeout(()=>{reconciliationYielded=true;},0);
    assert.equal(await reconcileStockBaseAgainstReport(),true,'large catalog comparison completes');
    clearTimeout(uiTimer);
    assert.ok(reconciliationYielded,'long comparisons yield to the UI instead of blocking it');
    assert.equal(state.stockBaseUnavailableRows.size,512,'only ТД Комплект rows participate in the large comparison');
    assert.equal(state.stockBaseMatchCache.size,32,'fuzzy scores are cached by normalized name, not recalculated for every SKU');
    state.report=originalReport;
    assert.equal(await reconcileStockBaseAgainstReport(),true,'the original statement can be reconciled again');
    assert.ok(d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'),'the warehouse hint mode is visually dimmed');
    const nameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    assert.ok(nameCell.classList.contains('stock-base-unavailable'),'unavailable nomenclature is highlighted for ТД Комплект');
    const pop=d.getElementById('warehouseStockPopover');
    const otherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    assert.ok(otherSupplierCell,'the non-ТД Комплект statement row remains visible');
    assert.ok(!otherSupplierCell.classList.contains('stock-base-unavailable'),'other suppliers are excluded from base comparison');
    assert.ok(state.stockBaseUnavailableRows.has(11),'a matching article code cannot replace a non-matching name');
    otherSupplierCell.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    d.querySelector('#tableBody [data-stock-row="11"] [data-edit-name="11"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'no popup appears when the only possible key is the article code');

    const percentInput=d.getElementById('stockSimilarityPercent');
    assert.match(percentInput.title,/сверка базы/i,'the percentage control says base matching uses names only');
    const setPercent=value=>{percentInput.value=String(value);percentInput.dispatchEvent(new w.Event('input',{bubbles:true}));};
    assert.ok(state.stockBaseUnavailableRows.has(10),'a match equal to the threshold is excluded');
    state.stockSimilarityPercent=79;
    const aboveThreshold=stockBaseSuggestions(items[2]);
    assert.equal(aboveThreshold.items.length,1,'a name match strictly above the threshold is offered');
    assert.equal(aboveThreshold.items[0].score,80);
    state.stockSimilarityPercent=80;
    setPercent(79);
    await waitForReconcile();
    assert.ok(!state.stockBaseUnavailableRows.has(10),'lowering the threshold below the 80% match accepts it');
    const fuzzyCell=d.querySelector('#tableBody [data-stock-row="10"]');
    fuzzyCell.querySelector('[data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'no base suggestion is shown when the row is not unavailable');
    setPercent(80);
    await waitForReconcile();
    assert.ok(state.stockBaseUnavailableRows.has(10),'a match equal to the 80% threshold remains excluded');
    d.querySelector('#tableBody [data-stock-row="10"] [data-edit-name="10"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'if no match is strictly above the threshold, nothing is shown');
    assert.equal(pop.querySelectorAll('[data-stock-base-product]').length,0,'below-threshold candidates are never selectable');

    const currentOtherSupplierCell=d.querySelector('#tableBody [data-stock-row="9"]');
    currentOtherSupplierCell.querySelector('[data-edit-name="9"]').dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(pop.classList.contains('hidden'),'hovering another supplier never opens base suggestions');
    const currentNameCell=d.querySelector('#tableBody [data-stock-row="8"]');
    const input=currentNameCell.querySelector('[data-edit-name="8"]');
    input.dispatchEvent(new w.MouseEvent('mouseover',{bubbles:true}));
    assert.ok(!pop.classList.contains('hidden'),'hover opens the base comparison suggestions');
    assert.match(pop.textContent,/Нет в наличии по базе/);
    const choices=[...pop.querySelectorAll('[data-stock-base-product]')];
    assert.deepEqual(choices.map(button=>Number(button.dataset.stockBaseProduct)),[2],'zero-stock catalog rows are never suggested');
    choices[0].click();
    await wait();
    assert.equal(calls.filter(call=>call.path==='api/stock-base/replace').length,1);
    assert.equal(state.rowMap.get(8).name,'Кабель медный силовой 3х1,5');
    assert.equal(state.rowMap.get(8).sku,'009');
    assert.equal(state.rowMap.get(8).barcode,'','changing the article clears its old barcode');
    assert.equal(state.rowMap.get(8).purchasePrice,13.4);
    assert.ok(!d.querySelector('#tableBody [data-stock-row="8"]').classList.contains('stock-base-unavailable'),'matched in-stock replacement is no longer red');
    assert.ok(state.hasUnsavedChanges,'replacement marks the statement as modified');

    baseButton.click();
    assert.equal(state.stockBaseMode,false);
    assert.ok(!d.querySelector('.stock-mode-controls').classList.contains('stock-base-active'));

    const selectedFile=new w.File(['XLSX'], 'custom.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(selectedFile);
    const uploadCall=calls.find(call=>call.path==='api/stock-base/upload');
    assert.ok(uploadCall,'selecting a custom base reaches the upload endpoint');
    assert.equal(uploadCall.options.body.get('file').name,'custom.xlsx');
    assert.equal(state.stockBaseFileName,'custom.xlsx');
    assert.equal(state.stockBaseRecords.length,0,'the previous client-side catalog is discarded after upload');
    assert.match(d.getElementById('toast').textContent,/custom\.xlsx.*ТД Комплект/);
    assert.equal(uploadButton.textContent,'Загрузить базу','successful upload does not replace the button label');
    assert.equal(baseStatus.textContent,'База сохранена','upload confirmation stays visible outside the menu item');
    assert.match(uploadButton.title,/custom\.xlsx/);

    await toggleStockBaseMode();
    assert.equal(state.stockBaseMode,true,'the existing «База» mode loads the newly uploaded catalog');
    const activeUpload=new w.File(['XLSX'], 'updated.xlsx', {type:'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
    await w.__stockBase.uploadStockBaseFile(activeUpload);
    assert.equal(state.stockBaseMode,true,'replacing the base while comparison is active refreshes that mode');
    assert.equal(state.stockBaseFileName,'updated.xlsx');
    assert.equal(state.stockBaseRecords.length,catalog.length);
    console.log('Stock-base UI and upload tests passed');
  }catch(error){
    console.error(error);
    process.exitCode=1;
  }finally{dom.window.close();}
})();
