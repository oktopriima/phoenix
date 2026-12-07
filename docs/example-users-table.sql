-- The example /api/v1/auth/login and /api/v1/users/me endpoints read this table.
-- Phoenix never creates or migrates tables; run this by hand on a local database only,
-- or point models.User at an existing table instead.
CREATE TABLE users (
    id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(255) NOT NULL,
    email      VARCHAR(255) NOT NULL UNIQUE,
    password   VARCHAR(255) NOT NULL, -- bcrypt hash
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- password: secret
INSERT INTO users (name, email, password)
VALUES ('Local User', 'local@example.com', '$2a$10$ZAwC2JBIIQIvcWk6P9WwGOuu49BlSQJ5aWCLLDTVkWUO.Ei//U1/y');
