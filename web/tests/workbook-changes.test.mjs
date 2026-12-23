import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile, writeFile, mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { packageOffice, workbookFixture } from '../../app-host/tests/office-fixtures.mjs';
import { inspectOffice, editOffice } from '../../app-host/src/office.mjs';
import { workbookChanges } from '../workbook-changes.mjs';

const spreadsheet = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const relationships = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const relationshipsFile = 'http://schemas.openxmlformats.org/package/2006/relationships';
const read = bytes => inspectOffice('xlsx', bytes, { changeMetadata: true }).sheets;

function structured(after) {
  const sheet = (id, name) => `<sheet name="${name}" sheetId="${id}" r:id="rId${id}"/>`;
  const part = (id, content) => [`xl/worksheets/sheet${id}.xml`,`<worksheet xmlns="${spreadsheet}">${content}</worksheet>`];
  const stable = '<sheetData><row r="1"><c r="A1"><v>123</v></c></row></sheetData>';
  const edited = `<cols><col min="2" max="2" width="${after ? 25 : 15}" customWidth="1"/></cols>
    <sheetData>
      <row r="1" ht="${after ? 21 : 14}" customHeight="1">
        <c r="A1"><v>${after ? 5 : 4}</v></c>
        <c r="B1"><f>A1*2</f><v>${after ? 10 : 8}</v></c>
        <c r="C1"><f>A1*${after ? 3 : 2}</f><v>${after ? 15 : 8}</v></c>
        <c r="D1" s="1"><v>7</v></c>
        <c r="E1"><v>123</v></c>
      </row>${after ? '<row r="2"><c r="A2"><v>70</v></c></row>' : ''}
    </sheetData>${after ? '<mergeCells><mergeCell ref="A3:B3"/></mergeCells>' : ''}`;
  return packageOffice({
    'xl/workbook.xml':`<workbook xmlns="${spreadsheet}" xmlns:r="${relationships}"><sheets>${
      after ? sheet(2,'Keep')+sheet(1,'Updated')+sheet(4,'New') : sheet(1,'Budget')+sheet(2,'Keep')+sheet(3,'Old')
    }</sheets></workbook>`,
    'xl/_rels/workbook.xml.rels':`<Relationships xmlns="${relationshipsFile}">${[1,2,3,4].map(id=>
      `<Relationship Id="rId${id}" Target="worksheets/sheet${id}.xml"/>`).join('')}</Relationships>`,
    'xl/styles.xml':`<styleSheet xmlns="${spreadsheet}"><fonts><font><name val="Example"/></font><font><b val="${after ? 1 : 0}"/></font></fonts><cellXfs><xf fontId="0"/><xf fontId="1"/></cellXfs></styleSheet>`,
    ...Object.fromEntries([part(1,edited),part(2,stable),part(3,stable),part(4,stable)]),
  });
}

test('workbook semantics keep cache, formulas, styles, ranges and sheet operations distinct',()=>{
  const {structure,sheets,truncated}=workbookChanges(read(structured(false)),read(structured(true)));
  assert.equal(truncated,false);
  for (const expected of [
    'Sheet renamed · Budget → Updated','Sheet position changed · Updated · 1 → 2','Sheet removed · Old','Sheet added · New',
    'Row settings changed · Updated · 1','Column settings changed · Updated · 2:2','Merged ranges changed · Updated · A3:B3',
  ]) assert.ok(structure.includes(expected),JSON.stringify(structure));
  const edits=sheets.find(sheet=>sheet.name==='Updated').changes;
  assert.deepEqual(edits.map(change=>[change.address,change.value,change.formula,change.cache,change.style]),[
    ['A1',true,false,false,false], ['B1',false,false,true,false], ['C1',false,true,false,false], ['D1',false,false,false,true], ['A2',true,false,false,false],
  ]);
  assert.deepEqual([edits[1].before.value,edits[1].after.value],['8','10']);
  assert.deepEqual([edits[2].before.formula,edits[2].after.formula],['A1*2','A1*3']);
  assert.equal(sheets.some(sheet=>sheet.name==='Keep'),false);
});

test('save and reopen keep untouched workbook content and formatting while recording exact cells',async()=>{
  const dir=await mkdtemp(join(tmpdir(),'noids-workbook-replay-'));
  try {
    const source=workbookFixture(), path=join(dir,'saved.xlsx');
    const bytes=editOffice('xlsx',source,{cells:{'0!B1':'6','0!C1':'=B1*3'}});
    await writeFile(path,bytes);
    const saved=await readFile(path), before=read(source), after=read(saved);
    assert.deepEqual(saved,bytes);
    assert.deepEqual(after[0].cells.find(cell=>cell.address==='A1'),before[0].cells.find(cell=>cell.address==='A1'));
    assert.equal(after[0].cells.find(cell=>cell.address==='B1').styleIndex,2);
    const {sheets}=workbookChanges(before,after);
    assert.deepEqual(sheets[0].changes.map(change=>change.address),['B1','C1']);
    assert.equal(sheets[0].changes[1].after.formula,'B1*3');
  } finally { await rm(dir,{recursive:true,force:true}); }
});
