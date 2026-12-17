import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Asterisk, CodeXml, ExternalLink, Eye, FilePenLine, Heading2, LockKeyhole,
  Minus, Moon, PenLine, Plus, Quote, RotateCcw, Settings2, Sun, Text, Undo2, WrapText,
} from "lucide-react";
import MarkdownCodeEditor, { type MarkdownEditorHandle } from "../admin/components/MarkdownCodeEditor";
import { Landscape } from "../public/landscape";
import { Excerpt } from "./excerpt";
import { articleCode, defaults, draftKey, readDraft, readSettings, settingsKey } from "./state";
import "../admin/admin.css";
import "./studio.css";

const editing = location.pathname.endsWith("/editor");
const saveError = "保存失败，请重试";

function useLocalForm<T>(key: string, read: () => T) {
  const [initial, setInitial] = useState(read);
  const [value, setValue] = useState(initial);
  const [message, setMessage] = useState("");
  const dirty = JSON.stringify(value) !== JSON.stringify(initial);

  function change(next: T) {
    setValue(next);
    setMessage("");
  }
  function save() {
    try {
      localStorage.setItem(key, JSON.stringify(value));
      setInitial(value);
      setMessage("已保存");
    } catch {
      setMessage(saveError);
    }
  }
  function revert() {
    setValue(initial);
    setMessage("");
  }
  return { value, change, dirty, save, revert, message };
}

function Settings() {
  const { value, change, dirty, save, revert, message } = useLocalForm(settingsKey, readSettings);
  const { scale, codeWrap, showMemos } = value;
  const setScale = (scale: number) => change({ ...value, scale });
  return <main className="workspace display">
    <header className="row">
      <h1>站点设置</h1>
      <a className="inline" href="/__demo/blog">访客视图 <ExternalLink size={15}/></a>
    </header>
    <div className="options">
      <section>
        <h2>访客可见性</h2>
        <div className="row line">
          <label id="memos-label" htmlFor="memos"><PenLine size={18}/>向访客展示短记</label>
          <button role="switch" id="memos" aria-checked={showMemos} aria-labelledby="memos-label"
            onClick={()=>change({ ...value, showMemos: !showMemos })}><span/></button>
        </div>
        <div className="row reading-options">
          <h2>阅读与显示</h2>
          <button type="button" className="inline reset" disabled={scale===100 && codeWrap}
            onClick={()=>change({ ...defaults, showMemos })}>
            <RotateCcw size={15}/>恢复默认
          </button>
        </div>
        <div className="row caption">
          <label htmlFor="scale">前台页面缩放</label>
          <output htmlFor="scale">{scale}%</output>
        </div>
        <div className="row slider">
          <button className="ico" aria-label="缩小" disabled={scale === 80} onClick={()=>setScale(scale-5)}><Minus/></button>
          <input id="scale" type="range" min="80" max="120" step="5" value={scale}
            aria-valuetext={scale+"%"} onChange={e=>setScale(e.target.valueAsNumber)}/>
          <button className="ico" aria-label="放大" disabled={scale === 120} onClick={()=>setScale(scale+5)}><Plus/></button>
        </div>
        <div className="row line">
          <label id="wrap-label" htmlFor="wrap"><WrapText size={18}/>代码块自动换行</label>
          <button role="switch" id="wrap" aria-checked={codeWrap} aria-labelledby="wrap-label"
            onClick={()=>change({ ...value, codeWrap: !codeWrap })}><span/></button>
        </div>
        <div className="row save">
          <button type="button" className="inline reset" disabled={!dirty} onClick={revert}>
            <Undo2 size={15}/>取消修改
          </button>
          <button type="button" className="primary" disabled={!dirty} onClick={save}>保存设置</button>
        </div>
        <div role="status" className={message === saveError ? "feedback error" : "feedback"}>{message}</div>
      </section>
      <section className="sample">
        <h2>访客预览</h2>
        <div className="paper">
          <div className="sample-nav">
            <strong>Wolves</strong>
            <span>首页</span><span>博客</span>{showMemos && <span>短记</span>}<span>作品</span>
          </div>
          <div style={{zoom: scale / 100}} data-wrap={codeWrap} className="prose specimen">
            <div className="row">
              <div className="inline"><Asterisk size={22}/>工程实践</div>
              <Landscape/>
            </div>
            <h3>把博客搬回自己的服务器</h3>
            <p>这次我先写了恢复脚本，再动手写首页。文章、标签和设置放进 SQLite，照片按原始文件存下来。</p>
            <pre tabIndex={0}><code>{articleCode}</code></pre>
          </div>
        </div>
      </section>
    </div>
  </main>;
}

function Editor() {
  const { value, change, dirty, save, message } = useLocalForm(draftKey, readDraft);
  const [preview, setPreview] = useState(false);
  const [warning, setWarning] = useState("");
  const [prefs] = useState(readSettings);
  const ref = useRef<MarkdownEditorHandle>(null);
  useEffect(() => {
    if (!dirty) return;
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);
  const valid = value.title.trim() && value.body.trim();
  function submit() {
    if (!valid) return setWarning("请填写标题和正文");
    setWarning("");
    save();
  }
  function insert(text: string) {
    const at = ref.current?.getSelectionHead() ?? 0;
    ref.current?.insertAtCursor((at && value.body[at-1] !== "\n" ? "\n\n" : "") + text);
  }
  return <main className={"editor " + (preview ? "preview" : "both")}>
    <header className="row editorHead">
      <a className="inline" href="/__demo/owner"><LockKeyhole size={16}/>私密文章</a>
      <div className="inline">
        <span role="status">{warning || message || (dirty ? "未保存" : "")}</span>
        <button className="primary" disabled={!dirty} onClick={submit}>保存</button>
      </div>
    </header>
    <input className="headline" aria-label="文章标题" placeholder="输入文章标题" value={value.title}
      onChange={e=>{ setWarning(""); change({ ...value, title:e.target.value }); }}/>
    <div className="row tools">
      <div className="inline">
        <button className="ico" disabled={preview} aria-label="二级标题" title="二级标题" onClick={()=>insert("## ")}><Heading2/></button>
        <button className="ico" disabled={preview} aria-label="引用" title="引用" onClick={()=>insert("> ")}><Quote/></button>
        <button className="ico" disabled={preview} aria-label="代码块" title="代码块" onClick={()=>insert("```sh\n"+articleCode+"\n```\n")}><CodeXml/></button>
      </div>
      <small className="wordcount">{value.body.replace(/\s/g,"").length} 字符</small>
      <button className="inline narrow-toggle" onClick={()=>setPreview(!preview)}>
        {preview ? <><Text size={16}/>编辑</> : <><Eye size={16}/>预览</>}
      </button>
    </div>
    <div className="panes">
      <div className="pane-editor">
        <MarkdownCodeEditor ref={ref} value={value.body} onChange={body=>{setWarning(""); change({...value,body});}}
          onPasteFiles={()=>setWarning("图片需在媒体库上传")} onSaveShortcut={submit}/>
      </div>
      <section className="pane-preview prose" data-wrap={prefs.codeWrap} aria-label="Markdown 预览">
        {value.body.trim() ? <Excerpt value={value.body}/> : <small>暂无正文</small>}
      </section>
    </div>
  </main>;
}

function Studio() {
  const [dark,setDark] = useState(()=>localStorage.getItem("wolves.theme") ?
    localStorage.getItem("wolves.theme")==="dark" : matchMedia("(prefers-color-scheme: dark)").matches);
  useEffect(()=>{ document.documentElement.classList.toggle("dark",dark); },[dark]);
  return <div className="studio">
    <aside>
      <div className="row">
        <a className="brand" href="/__demo/home">
          <svg width="26" height="22" viewBox="0 0 44 34" fill="currentColor" aria-hidden="true"><path d="M1 5 9 3l5 17L21 2l6 1 3 17L38 2l5 3-13 26h-6l-3-16-6 16-6 1z"/></svg>
          Wolves
        </a>
        <button className="ico" aria-label="切换主题" onClick={()=>{
          localStorage.setItem("wolves.theme",dark?"light":"dark"); setDark(!dark);
        }}>{dark ? <Sun/> : <Moon/>}</button>
      </div>
      <nav aria-label="后台导航">
        <a href="/__demo/editor" aria-label="写文章" className={editing?"active":""}><FilePenLine/>写文章</a>
        <a href="/__demo/settings" aria-label="设置" className={!editing?"active":""}><Settings2/>设置</a>
      </nav>
      <div className="aside-foot"><a href="/__demo/owner" className="inline"><ExternalLink size={16}/>查看前台</a></div>
    </aside>
    {editing ? <Editor/> : <Settings/>}
  </div>;
}

document.title = (editing ? "写文章" : "站点设置") + " · Wolves";
createRoot(document.getElementById("root")!).render(<Studio/>);
