CREATE TABLE IF NOT EXISTS events(txid text PRIMARY KEY, block bigint NOT NULL, name text NOT NULL, payload jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS batches(id text PRIMARY KEY, mill text, state text, rule_id text, rule_version bigint, laboratory text, report_id text, block bigint);
CREATE TABLE IF NOT EXISTS lots(id text PRIMARY KEY, batch_id text, bottler text, custodian text, state text, block bigint);
CREATE TABLE IF NOT EXISTS custody(lot_id text, seq int, custodian text, via text, block bigint, PRIMARY KEY(lot_id, seq));
CREATE TABLE IF NOT EXISTS transfers(id text PRIMARY KEY, lot_id text, from_org text, to_org text, state text);
CREATE TABLE IF NOT EXISTS rules(rule_id text, version bigint, status text, block bigint, PRIMARY KEY(rule_id, version));
CREATE TABLE IF NOT EXISTS checkpoint(id int PRIMARY KEY, last_block bigint NOT NULL);
