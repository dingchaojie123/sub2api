-- Line routes with two targets.
--
-- A route of a line now has up to two targets:
--   * target_line_name        ("line 1"): serves every request of the line, except the short ones below.
--                              It equals line_name when the line is not switched as a whole.
--   * short_target_line_name  ("line 2"): serves the requests that state a length of at most
--                              max_duration_seconds. A longer request, and a request whose length is
--                              not stated, goes to line 1 (or stays on the line itself when line 1
--                              is the line itself).
--
-- Typical use: a per-request line (up to 30 s) whose short requests go to a per-second line while
-- the customer is still billed on the line it asked for.
--
-- Migration 237 stored the one-target form: (target, max_duration_seconds) meant "requests of at
-- most N seconds go to the target, the rest stay on the line itself". Those rows are converted so
-- that they behave exactly the same: the old target becomes the short target and line 1 becomes
-- the line itself.
ALTER TABLE pp_video_line_routes
    ADD COLUMN IF NOT EXISTS short_target_line_name VARCHAR(255);

-- Dropped first: the conversion below makes target_line_name equal to line_name, which the old
-- check refused.
ALTER TABLE pp_video_line_routes DROP CONSTRAINT IF EXISTS pp_video_line_routes_not_self;

UPDATE pp_video_line_routes
   SET short_target_line_name = target_line_name,
       target_line_name       = line_name
 WHERE max_duration_seconds IS NOT NULL
   AND short_target_line_name IS NULL;

-- Line 1 may be the line itself only when there is a short rule to carry the route.
ALTER TABLE pp_video_line_routes
    ADD CONSTRAINT pp_video_line_routes_not_self
    CHECK (target_line_name <> line_name OR short_target_line_name IS NOT NULL);

-- The short target and the length limit come together, and the short target is another line.
ALTER TABLE pp_video_line_routes DROP CONSTRAINT IF EXISTS pp_video_line_routes_short_pair;
ALTER TABLE pp_video_line_routes
    ADD CONSTRAINT pp_video_line_routes_short_pair
    CHECK ((short_target_line_name IS NULL) = (max_duration_seconds IS NULL));

ALTER TABLE pp_video_line_routes DROP CONSTRAINT IF EXISTS pp_video_line_routes_short_not_self;
ALTER TABLE pp_video_line_routes
    ADD CONSTRAINT pp_video_line_routes_short_not_self
    CHECK (short_target_line_name IS NULL OR short_target_line_name <> line_name);
