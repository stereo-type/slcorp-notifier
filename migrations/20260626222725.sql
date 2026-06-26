-- Create "users" table
CREATE TABLE "users" (
  "id" uuid NOT NULL,
  "tenant_id" uuid NULL,
  "email" character varying(320) NOT NULL,
  "full_name" character varying(160) NOT NULL,
  "role" character varying(32) NOT NULL DEFAULT 'owner',
  "status" character varying(32) NOT NULL DEFAULT 'active',
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  "deleted_at" timestamptz NULL,
  PRIMARY KEY ("id")
);
-- Create index "idx_users_deleted_at" to table: "users"
CREATE INDEX "idx_users_deleted_at" ON "users" ("deleted_at");
-- Create index "idx_users_email" to table: "users"
CREATE UNIQUE INDEX "idx_users_email" ON "users" ("email");
-- Create index "idx_users_tenant_id" to table: "users"
CREATE INDEX "idx_users_tenant_id" ON "users" ("tenant_id");
