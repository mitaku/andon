-- 報告の今の中身の元のファイル名（拡張子つき。アップロードの口の X-Tray-Filename）。送らない前のバージョンのセルの中身は空。
-- R2 の中身の custom metadata（file）と同じ値で、掃除が中身を置き直すときに、ここから写す（重なった上げ直しで名前を落とさない）
ALTER TABLE reports ADD COLUMN file TEXT NOT NULL DEFAULT '';
