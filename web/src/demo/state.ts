export const defaults = { scale: 100, codeWrap: true, showMemos: true };
export const articleCode = 'sqlite3 data/blog.db "VACUUM INTO \'backup/blog.db\'"\nrsync -a --checksum --relative ./data/uploads/ ./backup/blog.db archive:/volumes/snapshots/wolves/weekly/';
export const original = {
  title: "冬天的木屋，和明年的计划",
  body: "## 回山里住几天\n\n把今年拍的照片洗出来，带两本没读完的书。等第一场雪落下，再给窗边的木桌刷一层油。\n\n> 每年都给自己留一段没有日程的时间。",
};

export const settingsKey = "wolves.demo.display";
export const draftKey = "wolves.demo.draft";

export function readSettings(): typeof defaults {
  return { ...defaults, ...JSON.parse(localStorage.getItem(settingsKey) ?? "null") };
}

export function readDraft(): typeof original {
  return JSON.parse(localStorage.getItem(draftKey) ?? "null") ?? original;
}
