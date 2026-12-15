import {openConsole,closeConsole,readConsoleConfig} from './lib/console.mjs';
const c=readConsoleConfig(),s=await openConsole(c,{role:'ADMIN'}),p=s.page;
try{ for(const path of process.argv.slice(2)){ const r=await p.request.get(c.baseURL+'/api/v1'+path); console.log('##',path,r.status()); console.log((await r.text()).slice(0,+process.env.MAX||4000)); } }finally{await closeConsole(s,c)}
