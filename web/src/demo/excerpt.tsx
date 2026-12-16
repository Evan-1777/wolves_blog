import { markdownLanguage } from "@codemirror/lang-markdown";

// The two local scenes share a small, text-only Markdown preview. Production uses Goldmark.
export function Excerpt({ value }: { value: string }) {
  const blocks = [];
  for (let node = markdownLanguage.parser.parse(value).topNode.firstChild; node; node = node.nextSibling) {
    const text = value.slice(node.from, node.to);
    if (node.name.startsWith("ATXHeading")) {
      blocks.push(<h2 key={node.from}>{text.replace(/^#+\s*/, "")}</h2>);
    } else if (node.name === "Blockquote") {
      blocks.push(<blockquote key={node.from}>{text.replace(/^> ?/gm, "")}</blockquote>);
    } else if (node.name === "FencedCode") {
      const code = node.getChild("CodeText");
      blocks.push(<pre key={node.from}><code>{code && value.slice(code.from,code.to)}</code></pre>);
    } else {
      blocks.push(<p key={node.from}>{text}</p>);
    }
  }
  return <>{blocks}</>;
}
