-- Claims as brokers send them, and the answer once decided.
create table claims (
	id          text primary key,
	body        jsonb not null,
	status      text not null default 'pending',  -- pending | decided
	decision    text,                             -- approve | deny | refer
	payout_eur  integer,
	cites       text[],
	received_at timestamptz not null default now(),
	decided_at  timestamptz
);
-- The decide workers take the oldest pending claim first.
create index claims_pending on claims (received_at) where status = 'pending';

-- The wiki, cut into chunks, each with its embedding (pgvector: the lab
-- creates the extension). 384 dimensions: the gateway's embedding model.
create table chunks (
	id        bigserial primary key,
	source    text not null,   -- the document's path in the wiki
	text      text not null,
	embedding vector(384) not null
);
create index chunks_embedding on chunks using hnsw (embedding vector_cosine_ops);
