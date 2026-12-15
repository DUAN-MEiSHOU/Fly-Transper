const sharp = require("sharp"),fs=require("node:fs");
(async()=>{
const sizes=[16,20,24,32,40,48,64,96,128,256];
const head=Buffer.alloc(6+16*sizes.length);
head.writeUInt16LE(1,2);head.writeUInt16LE(sizes.length,4)
const data=[head];let offset=head.length;
for(const [i,n] of sizes.entries()){
 const img=await sharp("assets/fly.svg",{density:288}).resize(n,n).png().toBuffer();
 const at=6+16*i;
 head[at]=head[at+1]=n%256;head.writeUInt16LE(1,at+4);head.writeUInt16LE(32,at+6);
 head.writeUInt32LE(img.length,at+8);head.writeUInt32LE(offset,at+12);offset+=img.length;data.push(img);
 if(n===256)fs.writeFileSync("assets/fly.png",img)
}
fs.writeFileSync("assets/fly.ico",Buffer.concat(data))
})()
