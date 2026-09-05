const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
const old=storage.findBoard('04 · 偏好设置'); if(old) old.remove();
const p=storage.pos(2,1);
const b=storage.board('04 · 偏好设置',p.x,p.y,1280,840);
storage.shell(b,{nav:'settings',crumb:['偏好设置']});
BD(b,1006,17,'2 组未保存','warn');
X(b,1150,19,'重置为默认',{size:12,c:T.fg3});

X(b,264,88,'偏好设置',{size:22,w:600});
X(b,264,124,'保存即生效，无需重启；密钥写入系统钥匙串，界面仅掩码回显',{size:12,c:T.fg3});

// 左侧分组导航
const groups=[['文本','DeepSeek'],['图像','Seedream'],['语音','seed-tts-2.0'],['合成','FFmpeg'],['资源','并发与预算']];
const dirty=[1,2];   // 图像、语音两组有未保存改动
groups.forEach(function(g,i){
  const y=168+i*56, on=i===1;
  if(on){R(b,264,y,208,48,{fill:T.cardHi,r:8});R(b,264,y+14,3,20,{fill:T.accent,r:2});}
  X(b,284,y+8,g[0],{size:13,w:on?500:400,c:on?T.fg:T.fg2});
  X(b,284,y+27,g[1],{size:10,c:T.fg3,mono:true});
  if(dirty.indexOf(i)>=0) R(b,452,y+21,7,7,{fill:T.warn,r:4,name:'脏标记'});
});
X(b,264,460,'· 表示该组有未保存改动',{size:11,c:T.fg3});
X(b,264,480,'切换分组不丢弃改动；「保存」统一提交全部分组',{size:11,c:T.fg3});

// 右侧表单
R(b,500,168,748,580,{fill:T.card,stroke:T.line,r:12,name:'图像设置'});
X(b,524,192,'图像生成',{size:16,w:500});
BD(b,624,190,'在线','run');
X(b,524,220,'唯一后端为火山方舟 Seedream，本地推理不在本版范围',{size:12,c:T.fg3});
X(b,860,706-32,'连通性检测不产生计费',{size:11,c:T.fg3,name:'探针说明'});
R(b,524,248,700,1,{fill:T.line});

let y=270;
F(b,524,y,700,'火山方舟 API Key','ARK-a1b2****f19a','');
X(b,524,y+66,'方舟控制台签发，仅用于生图；语音合成需另一套网关凭据',{size:11,c:T.fg3});
X(b,1140,y+66,'清除',{size:11,c:T.err});

y=372;
F(b,524,y,340,'模型','doubao-seedream-3-0-t2i-250415','');
F(b,884,y,340,'接入地址','https://ark.cn-beijing.volces.com','');

y=456;
F(b,524,y,220,'分镜宽度','2560 px','');
F(b,764,y,220,'分镜高度','1440 px','');
F(b,1004,y,220,'并发请求','2','');
X(b,524,y+74,'Seedream 5.0 要求宽×高 ≥ 3,686,400 像素，低于此值会被服务端拒绝',{size:11,c:T.fg3});

R(b,524,556,700,1,{fill:T.line});
X(b,524,574,'重试策略',{size:13,w:500});
const rt=[['限流 429','指数退避排队，上限 5 次'],['服务端 5xx','指数退避重试，上限 3 次'],['凭据失效 401','立即中止并提示重新配置'],['内容审核拒绝','中止并回显被拒提示词']];
rt.forEach(function(r,i){
  const ry=600+i*28;
  X(b,524,ry,r[0],{size:12,c:T.fg2,mono:true});
  X(b,700,ry,r[1],{size:12,c:T.fg3});
});

R(b,500,760,748,1,{fill:T.line});

B(b,860,706,116,'测试连通性','ghost');
B(b,988,706,112,'放弃更改','default');
B(b,1112,706,112,'保存','primary');
return 'ok';
