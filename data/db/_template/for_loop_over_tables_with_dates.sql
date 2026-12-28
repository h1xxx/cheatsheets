DO $$
DECLARE
    start_date    DATE := '2025-01-03';
    end_date      DATE := '2025-01-03';
    source_prefix TEXT := 'dht_daily_logs_';
    mv_prefix     TEXT := 'dht_agg_';

    curr_date     DATE;
    source_tbl    TEXT;
    mv_name       TEXT;
    idx_ip_name   TEXT;
    idx_hash_id_name TEXT;
BEGIN
    curr_date := start_date;

    WHILE curr_date <= end_date LOOP
        source_tbl    := source_prefix || to_char(curr_date, 'YYYY_MM_DD');
        mv_name       := mv_prefix     || to_char(curr_date, 'YYYY_MM_DD');
        idx_ip_name   := 'idx_' || mv_name || '_tbl_ip';
        idx_hash_id_name := 'idx_' || mv_name || '_tbl_hash_id';

        -- check if source exists
        IF NOT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename = source_tbl) THEN
            RAISE NOTICE 'Skipping missing source table: %', source_tbl;
            CONTINUE;
        END IF;
            
        RAISE NOTICE 'Processing % (Source: %) ...', mv_name, source_tbl;

        EXECUTE 'SET LOCAL work_mem = ''64MB'''; 

        EXECUTE format('DROP MATERIALIZED VIEW IF EXISTS %I', mv_name);
        EXECUTE format('
            CREATE MATERIALIZED VIEW %I AS 
            SELECT ip, hash_id 
            FROM %I 
            GROUP BY ip, hash_id 
            ORDER BY ip', 
            mv_name, source_tbl
        );

        RAISE NOTICE '  - Indexing...';
        EXECUTE format('CREATE INDEX %I ON %I (ip)', idx_ip_name, mv_name);
        EXECUTE format('CREATE INDEX %I ON %I (hash_id) INCLUDE (ip)', idx_hash_id_name, mv_name);
        EXECUTE format('ANALYZE %I', mv_name);
        COMMIT;

        curr_date := curr_date + 1;
    END LOOP;
END $$;
