-- Empty schemas for the test database.
--
-- The API reads five azerothcore schemas through one connection and refuses to start
-- when one of them is missing (see internal/platform/db). These CREATE DATABASE
-- statements give the integration tests the schema set the production server has, so
-- the guard and the connection itself can be verified before tables appear.
--
-- The charset/collation here are the defaults of the production schemas and must match
-- the CREATE DATABASE lines in db/schema/*.sql, which are generated from the production
-- values (scripts/dump-schema.sh -> discovery/schema/defaults.tsv). Tables are not
-- created here: scripts/testdb.sh loads db/schema/*.sql once the schemas exist.

CREATE DATABASE IF NOT EXISTS `acore_auth` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS `acore_characters` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS `acore_playerbots` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
CREATE DATABASE IF NOT EXISTS `acore_world` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS `aowow` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

-- The API user: a single account for all five schemas, no database name in the DSN.
CREATE USER IF NOT EXISTS 'acore'@'%' IDENTIFIED BY 'acore';
GRANT SELECT ON `acore_auth`.* TO 'acore'@'%';
GRANT SELECT ON `acore_characters`.* TO 'acore'@'%';
GRANT SELECT ON `acore_playerbots`.* TO 'acore'@'%';
GRANT SELECT ON `acore_world`.* TO 'acore'@'%';
GRANT SELECT ON `aowow`.* TO 'acore'@'%';
FLUSH PRIVILEGES;
