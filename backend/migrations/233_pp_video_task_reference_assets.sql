-- 管理端「客户视频任务」详情：保存用户提交的参考素材（图片 / 视频 / 音频）的链接，用于在详情里展示缩略图。
-- 内容是 JSON 数组文本，形如 [{"type":"image","role":"first_frame","name":"","url":"https://..."}]。
-- 只保存 http(s) 链接，不保存 data: 内联内容；仅用于展示，不参与计费或幂等判断。历史任务保持为空串。
ALTER TABLE pp_video_tasks
    ADD COLUMN IF NOT EXISTS reference_assets TEXT NOT NULL DEFAULT '';
