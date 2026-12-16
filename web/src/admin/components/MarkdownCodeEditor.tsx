import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { EditorState } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";

export interface MarkdownEditorHandle {
  getSelectionHead: () => number;
  insertAt: (pos: number, snippet: string) => void;
  insertAtCursor: (snippet: string) => void;
  setDocument: (next: string) => void;
  focus: () => void;
}

interface Props {
  value: string;
  onChange: (next: string) => void;
  onPasteFiles: (files: File[], pos: number) => void;
  onSaveShortcut: () => void;
}

const MarkdownCodeEditor = forwardRef<MarkdownEditorHandle, Props>(function MarkdownCodeEditor(
  { value, onChange, onPasteFiles, onSaveShortcut },
  ref
) {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const callbacksRef = useRef({ onChange, onPasteFiles, onSaveShortcut });
  callbacksRef.current = { onChange, onPasteFiles, onSaveShortcut };

  useEffect(() => {
    if (!hostRef.current) return;

    const saveBinding = keymap.of([
      {
        key: "Mod-s",
        run: () => {
          callbacksRef.current.onSaveShortcut();
          return true;
        },
      },
    ]);

    const state = EditorState.create({
      doc: value,
      extensions: [
        saveBinding,
        history(),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        markdown(),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ "aria-label": "Markdown 正文编辑区" }),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) {
            callbacksRef.current.onChange(update.state.doc.toString());
          }
        }),
        EditorView.domEventHandlers({
          paste: (event, view) => {
            const files = [...(event.clipboardData?.files ?? [])].filter((f) =>
              f.type.startsWith("image/")
            );
            if (files.length === 0) return false;
            event.preventDefault();
            const pos = view.state.selection.main.head;
            callbacksRef.current.onPasteFiles(files, pos);
            return true;
          },
        }),
      ],
    });

    const view = new EditorView({ state, parent: hostRef.current });
    viewRef.current = view;
    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, []);

  useImperativeHandle(ref, () => ({
    getSelectionHead() {
      return viewRef.current?.state.selection.main.head ?? 0;
    },
    insertAt(pos: number, snippet: string) {
      const view = viewRef.current;
      if (!view) return;
      const safePos = Math.max(0, Math.min(pos, view.state.doc.length));
      view.dispatch({
        changes: { from: safePos, to: safePos, insert: snippet },
        selection: { anchor: safePos + snippet.length },
      });
      view.focus();
    },
    insertAtCursor(snippet: string) {
      const view = viewRef.current;
      if (!view) return;
      const { from, to } = view.state.selection.main;
      view.dispatch({
        changes: { from, to, insert: snippet },
        selection: { anchor: from + snippet.length },
      });
      view.focus();
    },
    setDocument(next: string) {
      const view = viewRef.current;
      if (!view) return;
      if (view.state.doc.toString() === next) return;
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: next },
      });
    },
    focus() {
      viewRef.current?.focus();
    },
  }));

  return <div ref={hostRef} className="cm-host" />;
});

export default MarkdownCodeEditor;
