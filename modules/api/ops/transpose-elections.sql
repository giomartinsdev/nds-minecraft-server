-- Moves the old elections (elections/candidates/votes) into the new polls
-- (polls/poll_options/poll_votes), keeping every vote.
--
-- ## When to run
--
-- AFTER the new API has booted once on the database: `polls` and its two child
-- tables are created by the schema on boot, so before that there is nowhere to
-- write. Run it as the database owner:
--
--     kubectl -n persistence exec -i <postgres-pod> -- \
--       psql -U minecraft -d minecraft -v ON_ERROR_STOP=1 \
--       < apps/minecraft-api/ops/transpose-elections.sql
--
-- ## What it does NOT do
--
-- It never deletes anything. `elections`, `candidates` and `votes` stay exactly
-- as they are, so a mistaken run is undone by deleting the poll it created
-- (`DELETE FROM polls WHERE slug = '...'` cascades to its options and votes).
-- Drop the old tables by hand once the result looks right — the schema no
-- longer drops them on boot.
--
-- It is IDEMPOTENT: running it twice leaves the same rows. Polls, options and
-- votes all use ON CONFLICT DO NOTHING, and option ids are derived from the
-- candidate id (not random), so the second run maps the same candidate to the
-- same option.
--
-- ## The owner
--
-- An election had no owner (`elections` has no owner column); a poll does. The
-- transposed poll is owned by the operator account below, because it is the only
-- known admin — `owner_name` is rendered in the poll ("Criada por") and
-- `owner_uuid` decides who sees the owner controls. Change it here if the poll
-- should belong to someone else.
BEGIN;

DO $transpose$
DECLARE
    owner_uuid CONSTANT TEXT := '2b38b6a0-6c5b-3345-8047-89d204865ba4'; -- TaldoJovis
    owner_name CONSTANT TEXT := 'TaldoJovis';
    election   RECORD;
    moved_polls  INT := 0;
    moved_opts   INT := 0;
    moved_votes  INT := 0;
BEGIN
    -- A database that never ran the old feature has no `elections` at all. That
    -- is not an error: there is nothing to move.
    IF to_regclass('public.elections') IS NULL THEN
        RAISE NOTICE 'transpose: no elections table, nothing to do';
        RETURN;
    END IF;
    IF to_regclass('public.polls') IS NULL THEN
        RAISE EXCEPTION 'transpose: polls does not exist yet — boot the new API first';
    END IF;

    FOR election IN
        SELECT slug, title, ends_at, hide_results, position
        FROM elections
        ORDER BY position, slug
    LOOP
        INSERT INTO polls (slug, title, owner_uuid, owner_name,
                           ends_at, hide_results, position)
        VALUES (election.slug, election.title, owner_uuid, owner_name,
                election.ends_at, election.hide_results, election.position)
        ON CONFLICT (slug) DO NOTHING;
        moved_polls := moved_polls + 1;

        -- One option per candidate. The id is DERIVED from the candidate id so
        -- the script can be re-run: `opt_` + 8 hex of md5(candidate id). The
        -- position preserves the sign-up order (created_at).
        INSERT INTO poll_options (id, poll_slug, label, position, created_at)
        SELECT 'opt_' || substr(md5(c.id), 1, 8),
               c.election_slug,
               c.player_name,
               row_number() OVER (ORDER BY c.created_at, c.id) * 10,
               c.created_at
        FROM candidates c
        WHERE c.election_slug = election.slug
        ON CONFLICT DO NOTHING;
        GET DIAGNOSTICS moved_opts = ROW_COUNT;

        -- Every vote, mapped from the candidate to that candidate's option.
        -- The join is on the DERIVED id, which is what makes the mapping stable
        -- across runs. created_at/updated_at are preserved: the vote history is
        -- the reason this script exists.
        INSERT INTO poll_votes (poll_slug, voter_uuid, voter_name, option_id,
                                created_at, updated_at)
        SELECT v.election_slug,
               v.voter_uuid,
               v.voter_name,
               'opt_' || substr(md5(v.candidate_id), 1, 8),
               v.created_at,
               v.updated_at
        FROM votes v
        JOIN candidates c ON c.id = v.candidate_id
        WHERE v.election_slug = election.slug
        ON CONFLICT (poll_slug, voter_uuid) DO NOTHING;
        moved_votes := moved_votes + (SELECT count(*) FROM votes
                                      WHERE election_slug = election.slug);

        RAISE NOTICE 'transpose: % -> poll % (options=%, votes=%)',
            election.slug, election.title, moved_opts,
            (SELECT count(*) FROM votes WHERE election_slug = election.slug);
    END LOOP;

    RAISE NOTICE 'transpose: done (polls=%, last options=%, votes=%)',
        moved_polls, moved_opts, moved_votes;
END
$transpose$;

-- The check the operator should read before closing the transaction: every vote
-- in `votes` must have a matching row in `poll_votes`.
SELECT e.slug,
       (SELECT count(*) FROM votes v  WHERE v.election_slug = e.slug) AS old_votes,
       (SELECT count(*) FROM poll_votes pv WHERE pv.poll_slug = e.slug) AS new_votes,
       (SELECT count(*) FROM poll_options po WHERE po.poll_slug = e.slug) AS options
FROM elections e
ORDER BY e.slug;

COMMIT;
