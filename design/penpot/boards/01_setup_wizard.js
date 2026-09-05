const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
// ===== 01 首启配置向导 =====
let old=storage.findBoard('01 · 首启配置向导'); if(old) old.remove();
let p=storage.pos(0,0);
let b=storage.board('01 · 首启配置向导',p.x,p.y,1280,840);
R(b,330,120,620,600,{fill:T.card,stroke:T.line,r:14,name:'向导卡'});
R(b,362,152,34,34,{fill:T.accent,r:9});
X(b,373,159,'话',{size:17,w:700,c:'#FFFFFF'});
X(b,406,152,'话本工厂',{size:17,w:600});
X(b,406,174,'HUABEN FACTORY',{size:9,c:T.fg3,ls:1.4,mono:true});
X(b,880,160,'1 / 2',{size:12,c:T.fg3,mono:true});
R(b,362,214,556,1,{fill:T.line});

X(b,362,238,'配置凭据',{size:20,w:600});
X(b,362,270,'凭据存入系统钥匙串，不写入项目文件，界面仅掩码回显',{size:12,c:T.fg3});

F(b,362,308,556,'DeepSeek API Key','','sk-··········  用于剧本与分镜生成');
F(b,362,392,556,'火山方舟 API Key','','ARK-··········  生图与语音合成共用');
R(b,362,466,556,52,{fill:T.runBg,stroke:T.runLine,r:8});
X(b,378,482,'i',{size:13,c:T.run,w:600});
X(b,394,483,'分镜画面走 Seedream，语音合成走 doubao-tts，二者共用同一份方舟凭据',{size:12,c:T.fg2});

X(b,362,546,'运行依赖',{size:12,c:T.fg2,w:500});
R(b,362,568,556,56,{fill:T.input,stroke:T.line,r:8});
R(b,380,592,7,7,{fill:T.ok,r:4});
X(b,396,580,'FFmpeg 7.1.1 已检出',{size:13});
X(b,396,600,'/opt/homebrew/bin/ffmpeg',{size:11,c:T.fg3,mono:true});
X(b,846,589,'重新检测',{size:12,c:T.fg2});

R(b,362,654,556,1,{fill:T.line});
X(b,362,678,'亦可稍后于应用设置中补齐',{size:12,c:T.fg3});
B(b,690,670,104,'稍后配置','ghost');
B(b,806,670,112,'继续','primary');

return 'ok';
