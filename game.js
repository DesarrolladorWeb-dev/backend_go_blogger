(()=>{
const API="https://backend-go-blogger.onrender.com"; // ⚠️ cambia por tu URL de Render (sin barra final)
const root=document.getElementById("pp"),q=s=>root.querySelector(s);
const KB=["qwertyuiop","asdfghjklñ","⏎zxcvbnm⌫"],M={correct:"ok",present:"pr",absent:"no"};
const MSG=["","¡Suertudo! 🍀","¡Qué máquina! 🚀","¡Bravazo! 👏","¡Bacán! 😎","¡Uf, raspando! 😅","¡De pelos! 😮‍💨"];
const L=(k,d)=>{try{return JSON.parse(localStorage.getItem(k))??d}catch{return d}},S=(k,v)=>{try{localStorage.setItem(k,JSON.stringify(v))}catch{}};
let day,st,cur="",busy=false,tm;
const pid=L("pp_id")||(()=>{const i=String(crypto.randomUUID?crypto.randomUUID():Date.now()+""+Math.random());S("pp_id",i);return i})();

async function api(p,o){const c=new AbortController(),t=setTimeout(()=>c.abort(),60000);
 try{const r=await fetch(API+p,{...o,signal:c.signal}),d=await r.json();if(!r.ok)throw Error(d.error||"Error");return d}finally{clearTimeout(t)}}
const post=(p,b)=>api(p,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(b)});

function toast(t,ms=1800){const e=q(".toast");e.textContent=t;e.classList.add("on");clearTimeout(tm);tm=setTimeout(()=>e.classList.remove("on"),ms)}
const row=i=>q(".bd").children[i];
function shake(){const r=row(st.g.length);r.classList.add("sh");setTimeout(()=>r.classList.remove("sh"),420)}

function build(){
 q(".bd").innerHTML=Array.from({length:6},()=>`<div class="r">${'<div class="t"></div>'.repeat(5)}</div>`).join("");
 q(".kb").innerHTML=KB.map(l=>`<div class="kr">${[...l].map(k=>`<button class="k${"⏎⌫".includes(k)?" w":""}" data-k="${k}">${k}</button>`).join("")}</div>`).join("");
}
function ck(c,s){const k=q(`.k[data-k="${c}"]`);if(!k)return;const rk={no:1,pr:2,ok:3},cl=["ok","pr","no"].find(x=>k.classList.contains(x));
 if(!cl||rk[M[s]]>rk[cl]){k.classList.remove("ok","pr","no");k.classList.add(M[s])}}

function draw(add){const ts=row(st.g.length).children;[...ts].forEach((t,i)=>{t.textContent=cur[i]||"";t.className="t"+(cur[i]?" f":"")});if(add)ts[cur.length-1].classList.add("pop")}
function press(k){
 if(busy||!st||st.done)return;
 if(k==="Backspace"||k==="⌫"){cur=cur.slice(0,-1);draw()}
 else if(k==="Enter"||k==="⏎")submit();
 else if(/^[a-zñ]$/i.test(k)&&cur.length<5){cur+=k.toLowerCase();draw(true)}
}
function reveal(i,w,res,fast,cb){
 const ts=row(i).children;
 [...w].forEach((c,j)=>{
  const ap=()=>{ts[j].textContent=c;ts[j].classList.add("f",M[res[j]]);ck(c,res[j])};
  if(fast){ap();return}
  setTimeout(()=>{ts[j].classList.add("flip");setTimeout(ap,300)},j*320);
 });
 if(cb)setTimeout(cb,fast?0:5*320+400);
}
async function submit(){
 if(cur.length<5){shake();return toast("Faltan letras")}
 busy=true;
 try{
  const n=st.g.length+1,w=cur,d=await post("/api/guess",{guess:w,attempt:n});
  cur="";st.g.push({w,r:d.result});
  const done=d.solved||n===6;
  if(done){st.done=true;st.solved=d.solved;st.ans=d.answer||""}
  S("pp_st",st);
  reveal(n-1,w,d.result,false,()=>{busy=false;if(done)end(true)});
 }catch(e){busy=false;shake();toast(e.name==="AbortError"?"El servidor no responde":e.message)}
}

function streak(){const s=L("pp_s",{s:0,l:0});q(".sk").textContent="🔥 "+(s.l>=day-1?s.s:0)}
function end(live){
 if(live){
  const s=L("pp_s",{p:0,w:0,s:0,m:0,l:0});s.p++;
  if(st.solved){s.w++;s.s=s.l===day-1?s.s+1:1;s.m=Math.max(s.m,s.s)}else s.s=0;
  s.l=day;S("pp_s",s);
  if(st.solved){[...row(st.g.length-1).children].forEach((t,i)=>setTimeout(()=>t.classList.add("win"),i*110));confetti()}
  toast(st.solved?MSG[st.g.length]:"Era «"+st.ans.toUpperCase()+"». ¡Mañana te desquitas!",3000);
 }
 streak();setTimeout(()=>open("stats"),live?(st.solved?2300:2800):300);
}

let cdt;
function open(id){
 if(id==="stats"){
  const s=L("pp_s",{p:0,w:0,s:0,m:0,l:0});
  q("#sp").textContent=s.p;q("#sw").textContent=s.p?Math.round(100*s.w/s.p):0;
  q("#ss").textContent=s.l>=day-1?s.s:0;q("#sm").textContent=s.m;
  q("#after").hidden=!(st&&st.done);
  q("#join").hidden=!!st.sent;
  if(st&&st.done){lb();clearInterval(cdt);const f=()=>{const l=Date.now()-5*36e5,n=(Math.floor(l/864e5)+1)*864e5-l,h=Math.floor(n/36e5),m=Math.floor(n%36e5/6e4),c=Math.floor(n%6e4/1e3);q("#cd").textContent=[h,m,c].map(v=>String(v).padStart(2,"0")).join(":")};f();cdt=setInterval(f,1000)}
 }
 q("#"+id).classList.add("on");
}
const close=()=>{root.querySelectorAll(".m").forEach(m=>m.classList.remove("on"));clearInterval(cdt)};

async function lb(){
 try{const l=await api("/api/leaderboard"),o=q("#lb");o.innerHTML="";
  if(!l.length){o.innerHTML="<li>Sé el primero 🏆</li>";return}
  l.forEach(x=>{const li=document.createElement("li");li.textContent=x.nickname+" — "+x.attempts+"/6";o.appendChild(li)})}catch{}
}
function share(){
 const E={correct:"🟩",present:"🟨",absent:"⬛"},g=st.g.map(x=>x.r.map(r=>E[r]).join("")).join("\n"),s=L("pp_s",{s:0});
 const t=`🇵🇪 Palabra Peruana #${day} ${st.solved?st.g.length:"X"}/6 🔥${s.s}\n${g}\n${location.href}`;
 if(navigator.share)navigator.share({text:t}).catch(()=>{});
 else navigator.clipboard.writeText(t).then(()=>toast("¡Copiado! Pégalo donde quieras"));
}
async function send(){
 const b=q("#send");b.disabled=true;
 try{await post("/api/result",{player_id:pid,nickname:q("#nick").value,attempts:st.g.length,solved:!!st.solved});
  st.sent=true;S("pp_st",st);q("#join").hidden=true;toast("¡Ya estás en el ranking! 🏆");lb()}
 catch(e){toast("No se pudo guardar");b.disabled=false}
}

function confetti(){
 const c=q(".cf"),x=c.getContext("2d"),k=["#ff2e88","#ffb703","#12b5a6","#6a4bd8","#fff4e0"];
 c.width=innerWidth;c.height=innerHeight;
 const p=Array.from({length:150},()=>({x:innerWidth/2,y:innerHeight*.45,vx:(Math.random()-.5)*16,vy:-Math.random()*15-4,s:6+Math.random()*6,c:k[Math.random()*5|0],r:Math.random()*6}));
 let f=0;(function a(){x.clearRect(0,0,c.width,c.height);
  p.forEach(o=>{o.vy+=.35;o.x+=o.vx;o.y+=o.vy;o.r+=.2;x.save();x.translate(o.x,o.y);x.rotate(o.r);x.fillStyle=o.c;x.fillRect(-o.s/2,-o.s/2,o.s,o.s*.6);x.restore()});
  if(++f<190)requestAnimationFrame(a);else x.clearRect(0,0,c.width,c.height)})();
}

async function init(){
 build();
 try{day=(await api("/api/daily")).day}catch{q(".ld p").textContent="No se pudo conectar. Recarga la página.";return}
 q(".ld").style.display="none";q(".dy").textContent="Reto #"+day;
 st=L("pp_st",null);if(!st||st.day!==day)st={day,g:[],done:false};
 st.g.forEach((x,i)=>reveal(i,x.w,x.r,true));
 streak();
 if(st.done)end(false);else if(!L("pp_seen")){S("pp_seen",1);open("help")}
 q(".kb").addEventListener("click",e=>{const k=e.target.closest(".k");if(k)press(k.dataset.k)});
 document.addEventListener("keydown",e=>{if(e.ctrlKey||e.metaKey||e.altKey||/INPUT|TEXTAREA/.test(e.target.tagName))return;press(e.key)});
 root.querySelectorAll("[data-m]").forEach(b=>b.onclick=()=>open(b.dataset.m));
 root.querySelectorAll(".x").forEach(b=>b.onclick=close);
 root.querySelectorAll(".m").forEach(m=>m.addEventListener("click",e=>{if(e.target===m)close()}));
 q("#share").onclick=share;q("#send").onclick=send;
}
init();
})();
