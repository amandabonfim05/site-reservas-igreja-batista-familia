CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE config (
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  abre int NOT NULL DEFAULT 570,
  fecha int NOT NULL DEFAULT 1260,
  limite_sem_aprovacao int NOT NULL DEFAULT 1080,
  CHECK (abre >= 0 AND abre < fecha AND fecha <= 1440 AND abre % 30 = 0 AND fecha % 30 = 0 AND limite_sem_aprovacao % 30 = 0)
);
INSERT INTO config DEFAULT VALUES;

CREATE TABLE salas (
  id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  predio text NOT NULL CHECK (predio IN ('salao', 'antigo', 'novo')),
  nome text NOT NULL,
  ordem int NOT NULL,
  liberada boolean NOT NULL
);
INSERT INTO salas (predio, nome, ordem, liberada) VALUES ('salao', 'Salão principal', 0, true);
INSERT INTO salas (predio, nome, ordem, liberada) SELECT 'antigo', 'Sala ' || n, n, true FROM generate_series(1, 8) n ORDER BY n;
INSERT INTO salas (predio, nome, ordem, liberada) SELECT 'novo', 'Sala ' || n, 100 + n, false FROM generate_series(1, 9) n ORDER BY n;

CREATE TABLE bloqueios_fixos (
  id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  sala_id int NOT NULL REFERENCES salas(id),
  dia_semana int NOT NULL CHECK (dia_semana BETWEEN 0 AND 6),
  inicio int NOT NULL,
  fim int NOT NULL,
  motivo text NOT NULL,
  CHECK (inicio >= 0 AND inicio < fim AND fim <= 1440)
);
INSERT INTO bloqueios_fixos (sala_id, dia_semana, inicio, fim, motivo)
SELECT s.id, v.dia, v.ini, v.fim, v.motivo FROM salas s,
  (VALUES (0, 540, 780, 'Culto de domingo'), (0, 1050, 1260, 'Culto de domingo'), (2, 1140, 1260, 'Culto de terça')) AS v(dia, ini, fim, motivo)
WHERE s.predio = 'salao';

CREATE TABLE pedidos (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  codigo text NOT NULL UNIQUE,
  token text NOT NULL UNIQUE,
  nome text NOT NULL,
  email text NOT NULL,
  recorrente boolean NOT NULL DEFAULT false,
  status text NOT NULL CHECK (status IN ('confirmado', 'pendente', 'recusado', 'expirado', 'cancelado')),
  expira_em timestamptz,
  motivo text NOT NULL DEFAULT '',
  criado_em timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON pedidos (lower(email));
CREATE INDEX ON pedidos (expira_em) WHERE status = 'pendente';

CREATE TABLE ocorrencias (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pedido_id bigint NOT NULL REFERENCES pedidos(id),
  sala_id int NOT NULL REFERENCES salas(id),
  inicio timestamptz NOT NULL,
  fim timestamptz NOT NULL,
  ativa boolean NOT NULL DEFAULT true,
  CHECK (inicio < fim),
  CONSTRAINT sem_sobreposicao EXCLUDE USING gist (sala_id WITH =, tstzrange(inicio, fim) WITH &&) WHERE (ativa)
);
CREATE INDEX ON ocorrencias (pedido_id);
CREATE INDEX ON ocorrencias (inicio) WHERE ativa;

CREATE TABLE fila (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  token text NOT NULL UNIQUE,
  ip text NOT NULL,
  sala_id int NOT NULL REFERENCES salas(id),
  inicio timestamptz NOT NULL,
  fim timestamptz NOT NULL,
  estado text NOT NULL DEFAULT 'aguardando' CHECK (estado IN ('aguardando', 'vez', 'expirada', 'ocupado', 'concluida', 'saiu')),
  vez_ate timestamptz,
  visto_em timestamptz NOT NULL DEFAULT clock_timestamp(),
  criado_em timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX ON fila (sala_id) WHERE estado IN ('aguardando', 'vez');

CREATE TABLE pessoas_obs (
  email text PRIMARY KEY,
  observacoes text NOT NULL
);

CREATE TABLE avisos (
  id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  titulo text NOT NULL,
  texto text NOT NULL,
  ate date,
  criado_em timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admins (
  id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email text NOT NULL UNIQUE,
  senha_hash text
);
CREATE TABLE admin_convites (
  token_hash text PRIMARY KEY,
  admin_id int NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
  expira_em timestamptz NOT NULL
);
CREATE TABLE admin_sessoes (
  token_hash text PRIMARY KEY,
  admin_id int NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
  expira_em timestamptz NOT NULL
);

CREATE TABLE erros (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  quando timestamptz NOT NULL DEFAULT now(),
  nivel text NOT NULL,
  codigo text NOT NULL,
  onde text NOT NULL,
  detalhe text NOT NULL
);
