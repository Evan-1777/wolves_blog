import { useState } from "react";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { Asterisk, Check, Copy, FilePenLine, List, LockKeyhole, Menu, Settings2, Moon, PenLine, Search, Sun, X } from "lucide-react";
import { Landscape } from "./landscape";
import { articleCode, readDraft, readSettings, settingsKey } from "../demo/state";
import { Excerpt } from "../demo/excerpt";
import "./public.css";
import "./demo.css";

const home = "/__demo/home";
const article = "/__demo/article";
const privatePage = location.pathname === "/__demo/private";
const ownerRoute = privatePage || location.pathname === "/__demo/owner";
if (ownerRoute) sessionStorage.setItem("wolves.demo.owner", "1");
if (location.pathname === "/__demo/blog") sessionStorage.removeItem("wolves.demo.owner");
const owner = ownerRoute || sessionStorage.getItem("wolves.demo.owner") === "1";
const blog = owner ? "/__demo/owner" : "/__demo/blog";
const listing = location.pathname === blog;
const reading = location.pathname === article;
const draft = owner ? readDraft() : null;
const posts = [
  {
    title: "把博客搬回自己的服务器", category: "工程实践", date: "12.14",
    summary: "一台小主机，一个 SQLite 文件，十二年的文章。这次搬家，我从恢复备份开始。",
    sections: [
      ["从一份备份开始", "上个月整理硬盘，翻到一个叫 blog-final 的压缩包。解开以后，第一篇文章写于 2014 年。文字还在，图片却只剩下一串失效的地址。", "我试着在断网的笔记本上打开它。浏览器转了一会儿，页面里出现了几块空白。那一刻我才发现，这些年我备份的，只是博客的一部分。"],
      ["一个目录就够了", "这次我先写了恢复脚本，再动手写首页。文章、标签和设置放进 SQLite，照片按原始文件存下来。它们都住在同一个目录里。", "每个周日，我会在另一台机器上恢复一份副本，随机打开几篇带图的旧文章。"],
      ["写给以后的自己", "新站上线那天，我把第一篇文章里走失的照片找了回来。原来是一张傍晚的山路，光线很暗，远处的小木屋刚刚亮灯。"]
    ],
    quote: "如果明天就要搬家，我得知道该带走什么。",
    code: articleCode
  },
  {
    title: "在山里过了一个没有信号的周末", category: "生活随笔", date: "12.06",
    summary: "沿着旧林道往北走，直到最后一格信号也消失。",
    sections: [["林道尽头", "到木屋时雨刚停。屋檐下堆着半人高的柴，松针上的水滴落在背包上，像有人在轻轻敲门。"], ["夜里的声音", "我们在炉子边坐到深夜，听风从山谷另一头吹来。第二天，才发现手表忘在了车里。"]]
  },
  {
    title: "给命令行工具做一点减法", category: "工程实践", date: "11.28",
    summary: "删掉七个选项之后，我终于能记住每天要用的那条命令。",
    sections: [["从历史记录里找答案", "过去三个月，我用得最多的其实是同一组参数。把它们作为默认值，手册便短了一半。"], ["留下出口", "旧的脚本仍然可以显式指定输出格式。终端里留给人读的文字，进了管道就只剩下数据。"]]
  },
  {
    title: "纸张、字距与屏幕上的阅读", category: "设计笔记", date: "11.17",
    summary: "重读一本旧书时，在页边发现了排版的线索。",
    sections: [["摊开一本书", "那是一本开本很小的散文集。每行不到三十个字，四周留着宽宽的白边，拇指刚好可以按在那里。"], ["回到屏幕", "我试着把网页调窄一点。读完一行，视线回到下一行开头，变得轻松了许多。"]]
  },
  {
    title: "秋天的最后一卷胶片", category: "生活随笔", date: "11.02",
    summary: "照片洗出来时，窗外的树已经落光了叶子。",
    sections: [["三十六次快门", "九月装进相机的胶卷，直到十一月才拍完。第一张还是短袖，最后一张已经能看见呼出的白气。"], ["留一张空白", "最后那张曝光不足，只有窗户里的一小团橘色。我把它留在了相册的末尾。"]]
  },
  {
    title: "一套小而长久的笔记系统", category: "设计笔记", date: "10.24",
    summary: "五年过去，仍然每天打开的只有那个纯文本目录。",
    sections: [["按天写下", "每天只有一个文件，会议、读书和偶然的想法散落其中。日期是我最容易记起的索引。"], ["每月回看", "月末给自己泡一壶茶，把值得再读的段落挑出来。整理的时间，正好够喝完一壶。"]]
  }
];
const active = Number(new URLSearchParams(location.search).get("post"));
const post = posts[active] ?? posts[0];
const link = (index: number) => index ? article + "?post=" + index : article;

function Header() {
  return <header className="wrap mast">
    <a className="brand" href={home}>
      <svg width="29" height="24" viewBox="0 0 44 34" fill="currentColor" aria-hidden="true"><path d="M1 5 9 3l5 17L21 2l6 1 3 17L38 2l5 3-13 26h-6l-3-16-6 16-6 1z"/></svg>
      Wolves
    </a>
    <nav data-site-nav aria-label="主导航">
      <a href={home} className={location.pathname === home ? "current" : ""}>首页</a>
      <a href={blog} className={reading || listing || privatePage ? "current" : ""}>文章</a>
      <a href={home+"#notes"}>短记</a>
    </nav>
    <div className="inline">
      {owner && <a className="ico" href="/__demo/settings" aria-label="站点设置"><Settings2/></a>}
      <a className="ico" href={home+"?search#posts"} aria-label="搜索文章"><Search/></a>
      <button className="ico" data-theme-toggle aria-label="切换主题"><span data-icon="sun" hidden><Sun/></span><span data-icon="moon"><Moon/></span></button>
      <button className="ico mobile" data-menu-toggle aria-label="导航" aria-expanded="false"><Menu/></button>
    </div>
  </header>;
}

function Home() {
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("全部");
  const searching = new URLSearchParams(location.search).has("search");
  const visible = posts.map((item,index) => ({ ...item, index })).filter(item =>
    (searching || item.index > 0) && (category === "全部" || category === item.category) &&
    (item.title + item.summary + item.sections.flat().join("")).toLowerCase().includes(query.trim().toLowerCase()));
  return <>
    {!searching && <a className="lead" href={article}>
      <div>
        <div className="rubric"><Asterisk/>精选文章</div>
        <h1>{posts[0].title}</h1>
        <p>{posts[0].summary}</p>
        <div className="meta"><time>2026.12.14</time><i/>{posts[0].category}</div>
      </div>
      <Landscape/>
    </a>}
    <div className="columns">
      <section id="posts">
        {searching && <div className="find"><Search size={18}/><input autoFocus type="search" aria-label="搜索文章" placeholder="搜索文章" value={query} onChange={e=>setQuery(e.target.value)}/><a className="ico" href={home} aria-label="关闭搜索"><X/></a></div>}
        <div className="shelf">
          <h2>{searching ? "搜索结果" : "最近文章"}</h2>
          <div className="filters">{["全部", "工程实践", "生活随笔", "设计笔记"].map(name =>
            <button key={name} aria-pressed={name === category} onClick={()=>setCategory(name)}>{name}</button>)}</div>
        </div>
        {visible.map(item=><a className="entry" key={item.date} href={link(item.index)}>
          <time>{item.date}</time><h3>{item.title}</h3><span>{item.category}</span>
        </a>)}
        {!visible.length && <p className="empty" role="status">没有匹配的文章</p>}
      </section>
      <aside id="notes">
        <h2><PenLine size={18}/>短记</h2>
        <p>把书桌挪到了窗边。下午四点半，阳光刚好落在键盘上。</p><time>12 月 12 日</time>
        <p>今天的散步路线多绕了一公里，为了看街角那棵变黄的银杏。</p><time>12 月 3 日</time>
      </aside>
    </div>
  </>;
}

function Blog() {
  const [filter, select] = useState("全部");
  const categories = ["全部", ...new Set(posts.map(p=>p.category)), ...(owner ? ["私密"] : [])];
  return <section className="journal">
    <header className="row">
      <h1>文章</h1>
      {owner && <a className="ico" href="/__demo/editor" aria-label="编辑私密文章" title="编辑私密文章"><FilePenLine/></a>}
    </header>
    <div className="filters">{categories.map(name=>
      <button key={name} aria-pressed={name===filter} onClick={()=>select(name)}>{name}</button>)}</div>
    <div className="edition">2026</div>
    {draft && (filter==="全部" || filter==="私密") &&
      <a href="/__demo/private" className="entry">
        <time>12.16</time><h3>{draft.title}</h3><span className="locked"><LockKeyhole size={15}/>私密</span>
      </a>}
    {posts.map((item,index)=>(filter==="全部" || filter===item.category) &&
      <a className="entry" href={link(index)} key={item.date}>
        <time>{item.date}</time><h3>{item.title}</h3><span>{item.category}</span>
      </a>)}
  </section>;
}

function PrivateArticle() {
  return draft && <article className="journal personal">
    <div className="row">
      <div className="locked"><LockKeyhole size={16}/>私密</div>
      <a className="ico" aria-label="编辑文章" title="编辑文章" href="/__demo/editor"><FilePenLine/></a>
    </div>
    <h1>{draft.title}</h1>
    <time>2026.12.16</time>
    <div className="prose"><Excerpt value={draft.body}/><a href={blog}>返回文章列表</a></div>
  </article>;
}

function Code({ value }: { value: string }) {
  const [status, setStatus] = useState("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setStatus("已复制");
    } catch {
      setStatus("复制失败");
    }
    setTimeout(()=>setStatus(""),2000);
  }
  return <div className="snippet">
    <div className="row">Shell<span role="status">{status}</span><button className="ico" aria-label="复制代码" disabled={!!status} onClick={copy}>{status==="已复制" ? <Check/> : <Copy/>}</button></div>
    <pre><code>{value}</code></pre>
  </div>;
}

function Article() {
  return <>
    <div className="lead opening">
      <div>
        <div className="rubric"><Asterisk/>{post.category}</div>
        <h1>{post.title}</h1>
        <div className="meta"><time>2026.{post.date}</time><i/> {326 - posts.indexOf(post)*37} 阅读</div>
      </div>
      {post === posts[0] && <Landscape/>}
    </div>
    <div className="reading">
      <aside className="rail" aria-label="文章目录">
        <strong className="wide">文章目录</strong>
        <button className="mobile" data-toc-toggle aria-expanded="false"><List size={18}/>目录</button>
        <nav data-toc-nav>{post.sections.map(([title],i)=><a key={title} data-toc-id={"part"+i} href={"#part"+i}>{title}</a>)}</nav>
      </aside>
      <article className="prose">
        <p className="intro">{post.summary}</p>
        {post.sections.map(([title,...paragraphs],i)=><section key={title}>
          <h2 id={"part"+i}>{title}</h2>
          {paragraphs.map(line=><p key={line}>{line}</p>)}
          {i===0 && post.quote && <blockquote>{post.quote}</blockquote>}
          {i===1 && post.code && <Code value={post.code}/>}
        </section>)}
        <a href={blog}>返回文章列表</a>
      </article>
    </div>
  </>;
}

function displaySettings() {
  const { scale, codeWrap } = readSettings();
  const root = document.getElementById("root")!;
  root.style.zoom = String(scale / 100);
  root.dataset.wrap = String(codeWrap);
}
displaySettings();
window.addEventListener("pageshow", displaySettings);
window.addEventListener("storage", event => {
  if (event.key === settingsKey) displaySettings();
});
document.title = [reading ? post.title : privatePage ? draft?.title : listing ? "文章" : "", "Wolves"].filter(Boolean).join(" · ");
flushSync(()=>createRoot(document.getElementById("root")!).render(<>
  <Header/>
  <main id="app-content" className="wrap">{privatePage ? <PrivateArticle/> : listing ? <Blog/> : reading ? <Article/> : <Home/>}</main>
  <footer className="wrap row"><span>© 2026 Wolves</span><a href="#root">回到顶部</a></footer>
</>));
void import("./main");
