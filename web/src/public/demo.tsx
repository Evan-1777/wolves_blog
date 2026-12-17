import { useState } from "react";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { Asterisk, Check, Copy, FilePenLine, List, LockKeyhole, Menu, Settings2, Moon, PenLine, Search, Sun, Tags, X } from "lucide-react";
import { Bookplate } from "./bookplate";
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
    title: "把博客搬回自己的服务器", category: "工程实践", year: 2026, date: "12.14", tags: ["自托管", "博客", "self-hosted-knowledge-base"],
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
    title: "在山里过了一个没有信号的周末", category: "生活随笔", year: 2026, date: "12.06", tags: ["山野"],
    summary: "沿着旧林道往北走，直到最后一格信号也消失。",
    sections: [["林道尽头", "到木屋时雨刚停。屋檐下堆着半人高的柴，松针上的水滴落在背包上，像有人在轻轻敲门。"], ["夜里的声音", "我们在炉子边坐到深夜，听风从山谷另一头吹来。第二天，才发现手表忘在了车里。"]]
  },
  {
    title: "给命令行工具做一点减法", category: "工程实践", year: 2026, date: "11.28", tags: ["工具"],
    summary: "删掉七个选项之后，我终于能记住每天要用的那条命令。",
    sections: [["从历史记录里找答案", "过去三个月，我用得最多的其实是同一组参数。把它们作为默认值，手册便短了一半。"], ["留下出口", "旧的脚本仍然可以显式指定输出格式。终端里留给人读的文字，进了管道就只剩下数据。"]]
  },
  {
    title: "纸张、字距与屏幕上的阅读", category: "设计笔记", year: 2026, date: "11.17", tags: ["排版", "阅读"],
    summary: "重读一本旧书时，在页边发现了排版的线索。",
    sections: [["摊开一本书", "那是一本开本很小的散文集。每行不到三十个字，四周留着宽宽的白边，拇指刚好可以按在那里。"], ["回到屏幕", "我试着把网页调窄一点。读完一行，视线回到下一行开头，变得轻松了许多。"]]
  },
  {
    title: "秋天的最后一卷胶片", category: "生活随笔", year: 2026, date: "11.02", tags: ["摄影"],
    summary: "照片洗出来时，窗外的树已经落光了叶子。",
    sections: [["三十六次快门", "九月装进相机的胶卷，直到十一月才拍完。第一张还是短袖，最后一张已经能看见呼出的白气。"], ["留一张空白", "最后那张曝光不足，只有窗户里的一小团橘色。我把它留在了相册的末尾。"]]
  },
  {
    title: "一套小而长久的笔记系统", category: "设计笔记", year: 2026, date: "10.24", tags: ["工具", "阅读"],
    summary: "五年过去，仍然每天打开的只有那个纯文本目录。",
    sections: [["按天写下", "每天只有一个文件，会议、读书和偶然的想法散落其中。日期是我最容易记起的索引。"], ["每月回看", "月末给自己泡一壶茶，把值得再读的段落挑出来。整理的时间，正好够喝完一壶。"]]
  },
  {
    title: "雪线以下，沿溪走到松林", category: "生活随笔", year: 2025, date: "12.21", tags: ["山野", "摄影"],
    summary: "下雪前一天，背着相机沿溪走了十公里。",
    sections: [["北坡", "山脊白了一层，脚下却全是湿润的松针。溪水比夏天浅了一半，几块青石露出来，刚好够人落脚。"], ["最后的光", "回来洗照片，最喜欢的那张没有雪山。夕阳在对岸的树干上停了几分钟，照亮了树皮上很深的纹路。"]]
  },
  {
    title: "从一张旧地图里学到的排版", category: "设计笔记", year: 2025, date: "08.16", tags: ["排版"],
    summary: "在小镇的旧书店里找到一张手绘的徒步地图。",
    sections: [["地名之间", "地图上最细的字是溪流的名字。它们随着水道转弯，字距拉得很开。即使折痕从中间穿过，我还是一眼找到了去年的营地。"]]
  },
  {
    title: "用旧电脑搭建家庭相册，从整理底片到异地备份", category: "工程实践", year: 2025, date: "03.09", tags: ["自托管", "摄影"],
    summary: "把家里散落在三块硬盘上的照片放到一起。",
    sections: [["先把时间理顺", "决定动手的那天，母亲问我有没有十年前在海边拍的那张合照。文件夹里有三个夏天，最后是靠照片里的潮汐表认出了日期。"], ["再把原片收好", "旧电脑只负责生成缩略图。原片按年份放进只读目录，另外留一份离线备份。"]]
  }
];
const active = Number(new URLSearchParams(location.search).get("post"));
const post = posts[active] ?? posts[0];
const link = (index: number) => index ? article + "?post=" + index : article;

function Header({ showMemos }: { showMemos: boolean }) {
  return <header className="wrap mast">
    <a className="brand" href={home}>
      <svg width="29" height="24" viewBox="0 0 44 34" fill="currentColor" aria-hidden="true"><path d="M1 5 9 3l5 17L21 2l6 1 3 17L38 2l5 3-13 26h-6l-3-16-6 16-6 1z"/></svg>
      Wolves
    </a>
    <nav data-site-nav aria-label="主导航">
      <a href={home} className={location.pathname === home ? "current" : ""}>首页</a>
      <a href={blog} className={reading || listing || privatePage ? "current" : ""}>博客</a>
      {showMemos && <a href={home+"#notes"}>短记</a>}
    </nav>
    <div className="inline">
      {owner && <a className="ico" href="/__demo/settings" aria-label="站点设置"><Settings2/></a>}
      <a className="ico" href={home+"?search#posts"} aria-label="搜索文章"><Search/></a>
      <button className="ico" data-theme-toggle aria-label="切换主题"><span data-icon="sun" hidden><Sun/></span><span data-icon="moon"><Moon/></span></button>
      <button className="ico mobile" data-menu-toggle aria-label="导航" aria-expanded="false"><Menu/></button>
    </div>
  </header>;
}

function Home({ showMemos }: { showMemos: boolean }) {
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("全部");
  const searching = new URLSearchParams(location.search).has("search");
  const visible = posts.map((item,index) => ({ ...item, index })).filter(item =>
    (searching || (item.index > 0 && item.index < 6)) && (category === "全部" || category === item.category) &&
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
    <div className={showMemos ? "columns" : "columns solo"}>
      <section id="posts">
        {searching && <div className="find"><Search size={18}/><input autoFocus type="search" aria-label="搜索文章" placeholder="搜索文章" value={query} onChange={e=>setQuery(e.target.value)}/><a className="ico" href={home} aria-label="关闭搜索"><X/></a></div>}
        <div className="shelf">
          <h2>{searching ? "搜索结果" : "最近文章"}</h2>
          <div className="filters">{["全部", "工程实践", "生活随笔", "设计笔记"].map(name =>
            <button key={name} aria-pressed={name === category} onClick={()=>setCategory(name)}>{name}</button>)}</div>
        </div>
        {visible.map(item=><a className="entry" key={item.index} href={link(item.index)}>
          <time>{item.date}</time><h3>{item.title}</h3><span>{item.category}</span>
        </a>)}
        {!visible.length && <p className="empty" role="status">没有匹配的文章</p>}
      </section>
      {showMemos && <aside id="notes">
        <h2><PenLine size={18}/>短记</h2>
        <p>把书桌挪到了窗边。下午四点半，阳光刚好落在键盘上。</p><time>12 月 12 日</time>
        <p>今天的散步路线多绕了一公里，为了看街角那棵变黄的银杏。</p><time>12 月 3 日</time>
      </aside>}
    </div>
  </>;
}

function Blog() {
  const entries = posts.map((item,index)=>({
    title: item.title, category: item.category, date: item.date, year: item.year,
    tags: item.tags, href: link(index), private: false,
  }));
  if (draft) entries.unshift({
    title: draft.title, year: 2026, date: "12.16", category: "生活随笔",
    tags: ["山野"], href: "/__demo/private", private: true,
  });
  const categories = [...new Set(posts.map(p=>p.category))];
  const tags = [...new Set(entries.flatMap(p=>p.tags))].map(tag=>"#"+tag);
  const [filter, setFilter] = useState<string>(()=>history.state?.filter ?? "");
  const [expanded, expand] = useState(filter.startsWith("#"));
  function select(name: string) {
    setFilter(name);
    history.replaceState({ ...history.state, filter: name }, "");
  }
  const visible = entries.filter(p=>!filter || p.category===filter || p.tags.some(tag=>"#"+tag===filter));
  const years = [...new Set(visible.map(p=>p.year))];
  return <section className="catalog">
    <header className="catalog-head">
      <div className="catalog-title">
        <h1>文章目录</h1>
        <span role="status">{visible.length} 篇</span>
        {owner && <a className="ico" href="/__demo/editor" aria-label="编辑私密文章" title="编辑私密文章"><FilePenLine/></a>}
      </div>
      <Bookplate/>
    </header>
    <div className="directory-tools">
      <div className="sections" role="group" aria-label="分类">
        {["", ...categories].map(name=>
          <button key={name} aria-pressed={name===filter} onClick={()=>select(name)}>{name || "全部"}</button>)}
      </div>
      <button className="tag-toggle" aria-label={filter.startsWith("#") ? "标签 "+filter : "标签"} title="标签" aria-controls="catalog-tags"
        data-selected={filter.startsWith("#")}
        aria-expanded={expanded} onClick={()=>expand(!expanded)}>
        <Tags size={17}/><span>{filter.startsWith("#") ? filter : "标签"}</span>
      </button>
    </div>
    <div id="catalog-tags" hidden={!expanded}>
      {tags.map(tag=><button key={tag} aria-pressed={filter===tag} onClick={()=>select(tag===filter ? "" : tag)}>{tag}</button>)}
    </div>
    {years.map(year=><section className="volume" key={year}>
      <h2>{year}</h2>
      <ul>
        {visible.filter(p=>p.year===year).map(p=><li key={p.href}>
          <a href={p.href}>
            <span className="leader"><span>{p.title}{p.private && <LockKeyhole role="img" aria-label="私密" size={15}/>}</span></span>
            <time dateTime={year+"-"+p.date.replace(".","-")}>{p.date}</time>
          </a>
        </li>)}
      </ul>
    </section>)}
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
        <div className="meta"><time>{post.year}.{post.date}</time><i/> {326 - posts.indexOf(post)*37} 阅读</div>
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

const app = createRoot(document.getElementById("root")!);
function displaySettings() {
  const { scale, codeWrap, showMemos } = readSettings();
  const root = document.getElementById("root")!;
  root.style.zoom = String(scale / 100);
  root.dataset.wrap = String(codeWrap);
  const visible = owner || showMemos;
  app.render(<>
    <Header showMemos={visible}/>
    <main id="app-content" className="wrap">{privatePage ? <PrivateArticle/> : listing ? <Blog/> : reading ? <Article/> : <Home showMemos={visible}/>}</main>
    <footer className="wrap row"><span>© 2026 Wolves</span><a href="#root">回到顶部</a></footer>
  </>);
}
flushSync(displaySettings);
window.addEventListener("pageshow", displaySettings);
window.addEventListener("storage", event => {
  if (event.key === settingsKey) displaySettings();
});
document.title = [reading ? post.title : privatePage ? draft?.title : listing ? "文章目录" : "", "Wolves"].filter(Boolean).join(" · ");
void import("./main");
