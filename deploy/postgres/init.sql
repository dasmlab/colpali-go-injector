CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS documents (
    id text PRIMARY KEY,
    sha256 text NOT NULL,
    source_path text NOT NULL
);

CREATE TABLE IF NOT EXISTS chunks (
    id text PRIMARY KEY,
    document_id text NOT NULL REFERENCES documents (id),
    page integer NOT NULL,
    ordinal integer NOT NULL DEFAULT 0,
    text_content text NOT NULL,
    embedding vector(384)
);

CREATE INDEX IF NOT EXISTS chunks_embedding_idx
    ON chunks USING hnsw (embedding vector_cosine_ops);
