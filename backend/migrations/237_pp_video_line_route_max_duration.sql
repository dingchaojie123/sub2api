-- Line routes with a length limit.
--
-- `max_duration_seconds` makes a route apply only to requests that ask for at most that many
-- seconds: a customer line billed per request (up to 30 s) can then hand its short requests (say
-- up to 15 s) to a per-second line of another upstream, while the customer is still billed on the
-- line it asked for. A longer request, a request whose length is not stated (auto, missing) and a
-- request whose length cannot be read are served by the line itself.
--
-- NULL means the route applies to every request, as before this column existed. Every earlier row
-- keeps that behaviour.
ALTER TABLE pp_video_line_routes
    ADD COLUMN IF NOT EXISTS max_duration_seconds INT
    CHECK (max_duration_seconds IS NULL OR max_duration_seconds > 0);
