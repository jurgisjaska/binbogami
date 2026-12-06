--
-- Remove everything
--
SET FOREIGN_KEY_CHECKS=0;

DELIMITER $$
DROP PROCEDURE IF EXISTS TruncateAllTables$$
CREATE PROCEDURE TruncateAllTables()
BEGIN
    DECLARE done INT DEFAULT FALSE;
    DECLARE _table_name VARCHAR(255);
    DECLARE cur CURSOR FOR SELECT table_name FROM information_schema.tables WHERE table_schema = 'binbogami' AND TABLE_TYPE = 'BASE TABLE';
    DECLARE CONTINUE HANDLER FOR NOT FOUND SET done = TRUE;

    OPEN cur;

    read_loop: LOOP
        FETCH cur INTO _table_name;
        IF done THEN
            LEAVE read_loop;
        END IF;

        SET @s = CONCAT('TRUNCATE TABLE binbogami.', _table_name);
        PREPARE stmt FROM @s;
        EXECUTE stmt;
        DEALLOCATE PREPARE stmt;
    END LOOP;

    CLOSE cur;
END$$
DELIMITER ;

CALL TruncateAllTables();
DROP PROCEDURE TruncateAllTables;

SET FOREIGN_KEY_CHECKS=1;

--
-- Add users (all fixture users share the password `foobar123`)
--
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('68b329da-9893-4d34-9d6b-549302554020', 'jonas.quinn@sgc.example.com', 'Jonas', 'Quinn', null, 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 1, '2024-01-01 01:01:01', null, '2024-07-01 01:01:01', '2026-01-01 01:01:01');
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('aff84550-b21f-11ee-8ac0-5ab75f0c1cab', 'tealc.of.chulak@sgc.example.com', 'Teal\'c', 'Chulak', null, 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 1, '2024-01-01 01:01:01', '2026-01-01 12:48:42', '2024-01-01 01:01:01', null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', 'jack.oneil@sgc.example.com', 'Jack', 'O\'Neil', 'Colonel', 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 6, '2024-01-01 01:01:01', '2026-02-05 13:12:16', '2024-01-01 01:01:01', null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', 'samantha.carter@sgc.example.com', 'Samantha', 'Carter', 'Major', 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 4, '2024-01-01 01:01:01', '2026-02-05 13:12:16', '2024-01-01 01:01:01', null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', 'daniel.jackson@sgc.example.com', 'Daniel', 'Jackson', null, 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 1, '2024-01-01 01:01:01', '2026-01-01 12:48:42', '2024-01-01 01:01:01', null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', 'cameron.mitchell@sgc.example.com', 'Cameron', 'Mitchell', 'Colonel', 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 1, '2024-01-01 01:01:01', null, null, null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('7c8f9a0b-1234-4567-8901-abcdef123456', 'janet.fraiser@sgc.example.com', 'Janet', 'Fraiser', 'Chief Medical Officer', 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 4, '2026-01-01 01:01:01', null, '2026-01-01 01:01:01', null);
INSERT INTO binbogami.users (id, email, name, surname, position, salt, password, role, created_at, updated_at, confirmed_at, deleted_at) VALUES ('8d90ab1c-2345-5678-9012-bcdefa234567', 'vala.mal.doran@sgc.example.com', 'Vala', 'Mal Doran', 'Consultant', 'bUcdCORadqkbqHa1', '$2a$10$aIW8Elr5Q.2IXLl4ARI5hO6KGHT/DX4VGxPG0Od.CEUp7HQ.i8.Ry', 1, '2026-01-02 01:01:01', null, '2026-01-02 01:01:01', null);

--
-- Add invitations
--
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'george.hammond@sgc.example.com', null, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', null, '2026-01-05 15:46:35', null, null, '2028-01-01 01:01:01');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('0685f091-63c3-4d24-8765-e35680621101', 'walter.harriman@sgc.example.com', 2, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', null, '2026-01-05 15:46:35', null, null, '2028-06-01 12:00:00');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('b1fec990-1111-4ef8-bb6d-6bb9bd380a22', 'bratac@sgc.example.com', 1, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', null, '2026-01-05 15:46:35', '2026-01-06 10:00:00', null, '2028-12-31 23:59:59');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('c2afd001-2222-4ef8-bb6d-6bb9bd380a33', 'janet.fraiser@sgc.example.com', 4, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-01 01:00:00', '2026-01-01 01:00:30', '2026-01-01 01:01:01', '2028-01-01 01:01:01');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('d3bae112-3333-4ef8-bb6d-6bb9bd380a44', 'vala.mal.doran@sgc.example.com', null, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '8d90ab1c-2345-5678-9012-bcdefa234567', '2026-01-02 01:00:00', '2026-01-02 01:00:30', '2026-01-02 01:01:01', '2028-01-01 01:01:01');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('e4cbf223-4444-4ef8-bb6d-6bb9bd380a55', 'charles.kawalsky@sgc.example.com', 1, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', null, '2026-01-05 15:46:35', null, '2026-01-07 12:00:00', '2028-12-31 23:59:59');
INSERT INTO binbogami.invitations (id, email, role, created_by, user_id, created_at, opened_at, deleted_at, expired_at) VALUES ('f5dc0334-5555-4ef8-bb6d-6bb9bd380a66', 'jacob.carter@sgc.example.com', null, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', null, '2026-01-05 15:46:35', '2026-01-06 09:00:00', '2026-01-07 10:00:00', '2029-01-01 00:00:00');

--
-- Add password resets
--
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('27b8bb9a-dcfd-41cd-b60c-00f6cb7b89a1', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:23', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('aa7d1712-c6d0-488a-8b0d-0172f28b05d0', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:24', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('f686a0b8-4886-42b4-a2a1-03b6bf21a045', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:27', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('c8b5bde0-6190-4ce7-84b9-0f8243ce274a', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:26', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('f729b34c-8563-4e9c-9ab8-161212b8fa1f', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:25', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('1b014ea0-fb87-469a-9c43-1da4def16164', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:56:18', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('d9cdff05-325a-46f3-a14a-223995f86334', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:56:20', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('6a8d7b6a-5de0-4961-b982-26943092884b', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:35', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('e2900b08-d6f5-4e98-9159-2f532d8c097c', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:35', null, '2027-01-01 01:01:01');
INSERT INTO binbogami.user_password_resets (id, user_id, ip, user_agent, created_at, opened_at, expire_at) VALUES ('4a60bad4-bdfd-4cb4-ba2d-30fde81eb90a', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '::1', 'PostmanRuntime/7.51.0', '2026-01-07 12:53:32', null, '2027-01-01 01:01:01');

--
-- Add books
--
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'Year 2025', 'The book for year of 2025', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-12 16:46:42', null, null, '2026-01-13 16:46:52');
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'Year 2026', 'The book for year of 2026', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 16:46:32', null, null, null);
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'Year 2025 deleted', 'Book that was created incorrect and deleted', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-12 16:46:47', null, '2026-01-13 16:46:59', null);
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'Year 2026 - Off-World Trade & Barter', 'Financial ledger for off-world trading, naquadah exchanges, and planetary bartering', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-15 09:00:00', '2026-02-10 14:30:00', null, null);
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'Year 2024 - BC-303 Prometheus R&D', 'Financial book for deep space battlecruiser engineering, telemetry, and alien tech integration', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 10:00:00', '2024-12-15 11:20:00', null, '2025-01-05 09:00:00');
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'Year 2026 - Alpha Site Base Operations', null, 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-02-01 08:00:00', null, null, null);
INSERT INTO binbogami.books (id, name, description, created_by, created_at, updated_at, deleted_at, closed_at) VALUES ('4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'Year 2024 - NID Special Operations', 'Confiscated rogue NID financial ledger, closed and soft-deleted after SGC investigation', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-01 00:00:00', '2024-01-20 12:00:00', '2024-01-20 12:05:00', '2024-01-20 12:00:00');


-- 
-- Add categories
-- 
INSERT INTO binbogami.categories (id, name, description, color, icon, created_by, created_at, updated_at, deleted_at) VALUES ('d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'Mission Supplies', 'P90 ammo, C4, and standard issue gear', '#4CAF50', 'boxes-stacked', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-15 08:30:00', null, null);
INSERT INTO binbogami.categories (id, name, description, color, icon, created_by, created_at, updated_at, deleted_at) VALUES ('f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'Artifact Research', 'Tools and resources for archaeological analysis', '#2196F3', 'microscope', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-15 09:15:00', null, null);
INSERT INTO binbogami.categories (id, name, description, color, icon, created_by, created_at, updated_at, deleted_at) VALUES ('1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'Deep Space Telemetry', 'Cover story expenses and patent fees', '#9E9E9E', 'satellite-dish', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-15 10:00:00', null, null);
INSERT INTO binbogami.categories (id, name, description, color, icon, created_by, created_at, updated_at, deleted_at) VALUES ('01234567-89ab-4cde-a012-34567890abcd', 'Mess Hall Provisions', 'Candles and Jaffa cakes', '#FF9800', 'utensils', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-15 11:45:00', null, null);
INSERT INTO binbogami.categories (id, name, description, color, icon, created_by, created_at, updated_at, deleted_at) VALUES ('fedcba98-7654-4321-8fed-cba987654321', 'NID Black Budget', 'Off-book acquisitions (Unauthorized)', '#000000', 'user-secret', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-01 00:00:00', '2024-01-20 12:00:00', '2024-01-20 12:00:00');

--
-- Add locations (50 fixtures: 26 active, 24 deleted)
--
INSERT INTO binbogami.locations (id, name, description, address, created_by, created_at, updated_at, deleted_at) VALUES
('e0000000-0000-4000-8000-000000000001', 'Cheyenne Mountain Complex', 'SGC Headquarters Base', '1 Norad Rd, Colorado Springs, CO 80906, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 10:00:00', '2024-02-01 12:00:00', null),
('e0000000-0000-4000-8000-000000000002', 'Gate Room (Sub-Level 28)', 'Stargate Operation Room', 'Sub-Level 28, Cheyenne Mountain Complex, CO, USA', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-11 11:00:00', null, null),
('e0000000-0000-4000-8000-000000000003', 'Alpha Site', 'Primary off-world emergency evacuation site', null, '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-12 09:30:00', null, null),
('e0000000-0000-4000-8000-000000000004', 'Beta Site', 'Secondary backup off-world facility', 'P4X-639 Sector 4', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-15 14:00:00', '2024-03-10 08:15:00', null),
('e0000000-0000-4000-8000-000000000005', 'Gamma Site', 'Research facility focused on bio-weapons and alien flora', null, '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-18 16:20:00', null, null),
('e0000000-0000-4000-8000-000000000006', 'Area 51 Groom Lake Facility', 'Top secret alien technology study lab', 'Groom Lake Rd, Rachel, NV 89001, USA', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-20 08:00:00', '2024-04-05 11:30:00', null),
('e0000000-0000-4000-8000-000000000007', 'Chulak High Council Chamber', null, 'Province of Ma\'tok, Chulak', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-22 13:45:00', null, null),
('e0000000-0000-4000-8000-000000000008', 'Tok\'ra Tunnels - Revanna', 'Underground crystal base of the Tok\'ra resistance', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-25 10:10:00', null, null),
('e0000000-0000-4000-8000-000000000009', 'Atlantis Control Tower', 'Central spire operations deck', 'Lantean Ocean, Pegasus Galaxy', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2024-02-01 12:00:00', '2024-05-12 15:00:00', null),
('e0000000-0000-4000-8000-000000000010', 'Abydos Temple of Ra', 'Ancient pyramid research site', 'Great Pyramid Plaza, Abydos', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-03 09:00:00', null, null),
('e0000000-0000-4000-8000-000000000011', 'Langara Capital City Archive', 'Jonas Quinn\'s primary research vault', 'Kelowna District 1, Langara', '68b329da-9893-4d34-9d6b-549302554020', '2024-02-05 11:30:00', null, null),
('e0000000-0000-4000-8000-000000000012', 'Pentagon Deep Space Operations', 'Homeworld Command liaison office', '1400 Defense Pentagon, Washington, DC 20301, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-08 14:15:00', '2024-06-01 09:00:00', null),
('e0000000-0000-4000-8000-000000000013', 'P3X-888 Unas Village', 'Original homeworld of the Stargate symbiotes and Unas', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-10 15:45:00', null, null),
('e0000000-0000-4000-8000-000000000014', 'Tollana High Council Plaza', 'Tollan Curia administrative center', 'New Tollana Central Ring', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-12 10:20:00', null, null),
('e0000000-0000-4000-8000-000000000015', 'Dakara Temple Sanctuary', 'Ancient temple hosting the superweapon device', 'Dakara Sacred Valley', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-02-15 13:10:00', '2024-06-15 11:00:00', null),
('e0000000-0000-4000-8000-000000000016', 'SGC Infirmary (Sub-Level 21)', 'Chief Medical Officer surgical suite and quarantine', 'Sub-Level 21, Cheyenne Mountain Complex, CO, USA', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-02-18 08:30:00', null, null),
('e0000000-0000-4000-8000-000000000017', 'Lucian Alliance Trading Post', 'Black market bazaar and supply depot', 'Border Outpost 4, Sector 7', '8d90ab1c-2345-5678-9012-bcdefa234567', '2024-02-20 17:00:00', null, null),
('e0000000-0000-4000-8000-000000000018', 'Prometheus Hangar - Nevada', 'BC-303 battlecruiser assembly facility', 'Dry Lake Bed Airbase, NV, USA', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2024-02-22 12:00:00', '2024-07-01 10:30:00', null),
('e0000000-0000-4000-8000-000000000019', 'P3X-984 Tok\'ra Alpha Base', 'Secondary subterranean outpost', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-25 14:30:00', null, null),
('e0000000-0000-4000-8000-000000000020', 'Hebridan Mining Outpost', 'Tech-exchange orbital station', 'Hebridan Outer Belt Station 3', '68b329da-9893-4d34-9d6b-549302554020', '2024-02-28 09:15:00', null, null),
('e0000000-0000-4000-8000-000000000021', 'Cimmeria Hall of Thor', 'Asgard protected world sanctuary', 'Thor\'s Valley, Cimmeria', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-03-01 11:00:00', null, null),
('e0000000-0000-4000-8000-000000000022', 'SGC Briefing Room (Sub-Level 27)', 'SG-1 mission planning conference hall', 'Sub-Level 27, Cheyenne Mountain Complex, CO, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-03-05 08:45:00', '2024-07-10 14:20:00', null),
('e0000000-0000-4000-8000-000000000023', 'P2X-555 Research Station', null, 'Polar Research Compound 1', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-03-08 16:10:00', null, null),
('e0000000-0000-4000-8000-000000000024', 'Free Jaffa Camp - Hak\'tyl', 'Ishta\'s warrior training encampment', 'Hak\'tyl Woodlands Sanctuary', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-03-10 13:00:00', null, null),
('e0000000-0000-4000-8000-000000000025', 'Vagonbrei Ruins', 'Arthurian legend search excavation site', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-03-12 10:00:00', null, null),
('e0000000-0000-4000-8000-000000000026', 'Vala\'s Warehouse Depot', 'Salvaged cargo storage hangar', 'Free Port Terminal 9, Sector 12', '8d90ab1c-2345-5678-9012-bcdefa234567', '2024-03-15 15:30:00', '2024-07-20 09:00:00', null),
('e0000000-0000-4000-8000-000000000027', 'Decommissioned Alpha Site 1', 'Compromised by Anubis forces and abandoned', 'P3X-984 Sector 2', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-05 08:00:00', '2024-01-14 12:00:00', '2024-01-14 12:05:00'),
('e0000000-0000-4000-8000-000000000028', 'Old NID Safehouse Alpha', 'Raid target, decommissioned by SGC', '404 Forest Rd, Seattle, WA 98101, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-06 09:00:00', null, '2024-01-20 18:00:00'),
('e0000000-0000-4000-8000-000000000029', 'Destroyed Tok\'ra Base - Vorash', 'Evacuated prior to star supernova expansion', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-07 10:30:00', null, '2024-02-01 10:00:00'),
('e0000000-0000-4000-8000-000000000030', 'P3X-797 Land of Light Camp', 'Temporary quarantine zone, relocated', 'Light Side Citadel Outpost', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-08 11:15:00', null, '2024-02-05 14:00:00'),
('e0000000-0000-4000-8000-000000000031', 'P3X-595 Drinking Club Outpost', 'Unauthorized recreation hub', null, '8d90ab1c-2345-5678-9012-bcdefa234567', '2024-01-09 16:00:00', null, '2024-02-10 11:00:00'),
('e0000000-0000-4000-8000-000000000032', 'P34-353 Naquadah Mine Site 1', 'Exhausted mineral extraction pit', 'Sector 1 Mine shaft A', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 13:45:00', null, '2024-02-15 16:30:00'),
('e0000000-0000-4000-8000-000000000033', 'P4X-639 Time Loop Observatory', 'Malfunctioning Ancient device site, sealed off', 'Plateau Ridge Ruins', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-12 14:00:00', null, '2024-02-20 09:10:00'),
('e0000000-0000-4000-8000-000000000034', 'Old Sub-Level 28 Armory', 'Remodeled into secondary generator room', 'Sub-Level 28 Room 14B, Cheyenne Mountain, CO, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-14 15:20:00', '2024-02-22 10:00:00', '2024-02-25 12:00:00'),
('e0000000-0000-4000-8000-000000000035', 'Ketan Research Outpost', 'Biological containment failure, destroyed', null, '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-15 08:30:00', null, '2024-03-01 17:00:00'),
('e0000000-0000-4000-8000-000000000036', 'P3X-234 Sentinel Shrine', 'Alien planetary defense array location', 'High Mountain Summit Altar', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-16 09:50:00', null, '2024-03-05 13:40:00'),
('e0000000-0000-4000-8000-000000000037', 'Apophis Flagship Docking Bay', 'Goa\'uld vessel mothership hangar, obliterated', 'Netu Orbital Ring', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-18 10:10:00', null, '2024-03-10 11:20:00'),
('e0000000-0000-4000-8000-000000000038', 'P3X-562 Crystal Entity Valley', 'Restricted zone after incident', 'Canyon Sector 5', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-20 11:00:00', null, '2024-03-15 15:00:00'),
('e0000000-0000-4000-8000-000000000039', 'NID Warehouse - Chicago', 'Seized illegal arms facility', '550 W Adams St, Chicago, IL 60661, USA', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-22 12:30:00', '2024-03-18 09:00:00', '2024-03-20 10:00:00'),
('e0000000-0000-4000-8000-000000000040', 'Kelowna Trinium Refinery', 'Industrial plant collapsed in earthquake', 'Industrial Zone 4, Kelowna, Langara', '68b329da-9893-4d34-9d6b-549302554020', '2024-01-24 14:15:00', null, '2024-03-25 14:30:00'),
('e0000000-0000-4000-8000-000000000041', 'P4X-351 Icarus Base', 'Core overload explosion, evacuated', null, '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-26 15:40:00', null, '2024-04-01 08:00:00'),
('e0000000-0000-4000-8000-000000000042', 'P3X-111 Tok\'ra Temporary Camp', 'Moved after Goa\'uld patrol detection', 'Desert Oasis Ridge 2', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-28 16:50:00', null, '2024-04-05 12:15:00'),
('e0000000-0000-4000-8000-000000000043', 'P2X-338 Ziggurat Vault', 'Ancient tomb research camp, sealed', 'Babylonian Style Ruins, Sector 1', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-30 17:00:00', null, '2024-04-10 16:00:00'),
('e0000000-0000-4000-8000-000000000044', 'Trust Safehouse - Seattle', 'Rogue NID faction hideout destroyed by C4', '1200 5th Ave, Seattle, WA 98101, USA', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2024-02-01 18:20:00', null, '2024-04-15 11:30:00'),
('e0000000-0000-4000-8000-000000000045', 'P3X-666 Medical Field Hospital', 'In honor of Janet Fraiser, location relocated', 'Valley Outpost B', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-02-03 09:10:00', null, '2024-04-20 14:00:00'),
('e0000000-0000-4000-8000-000000000046', 'P3X-403 Mine Headquarters', 'Unas treaty area, original camp closed', 'River Bed Valley Camp', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-02-05 10:25:00', null, '2024-04-25 10:00:00'),
('e0000000-0000-4000-8000-000000000047', 'Vala\'s Black Market Smuggling Ship', 'Cargo vessel seized and scrapped', 'Docking Slip 4, Orban Trading Station', '8d90ab1c-2345-5678-9012-bcdefa234567', '2024-02-07 11:40:00', null, '2024-05-01 09:30:00'),
('e0000000-0000-4000-8000-000000000048', 'P4S-237 Lord Mot\'s Fortress', 'Goa\'uld stronghold liberated and dismantled', 'Fortress Citadel Peak', '68b329da-9893-4d34-9d6b-549302554020', '2024-02-09 13:00:00', null, '2024-05-05 15:45:00'),
('e0000000-0000-4000-8000-000000000049', 'P3X-774 Nox Sanctuary Lodge', 'Hidden enclave entry point, sealed by Nox', null, '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-11 14:15:00', null, '2024-05-10 18:00:00'),
('e0000000-0000-4000-8000-000000000050', 'P3X-775 Talthus Colony Ship Landing Site', 'Temporary settlement site, colony relocated', 'Coastal Plains Landing Strip', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-02-13 15:30:00', null, '2024-05-15 12:00:00');

--
-- Add books_categories
--
INSERT INTO binbogami.books_categories (book_id, category_id, created_by, created_at, deleted_at) VALUES
('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 17:00:00', null),
('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 17:05:00', null),
('9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '01234567-89ab-4cde-a012-34567890abcd', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-15 09:30:00', null),
('8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 10:30:00', null),
('4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-01 00:05:00', '2024-01-20 12:05:00');

--
-- Add books_locations
--
INSERT INTO binbogami.books_locations (book_id, location_id, created_by, created_at, deleted_at) VALUES
('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'e0000000-0000-4000-8000-000000000001', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 17:00:00', null),
('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'e0000000-0000-4000-8000-000000000002', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 17:05:00', null),
('7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'e0000000-0000-4000-8000-000000000003', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-01 17:10:00', null),
('9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'e0000000-0000-4000-8000-000000000017', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-15 09:45:00', null),
('8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'e0000000-0000-4000-8000-000000000006', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 11:00:00', null),
('8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'e0000000-0000-4000-8000-000000000018', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 11:15:00', null),
('3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'e0000000-0000-4000-8000-000000000003', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-02-01 08:30:00', null);

--
-- Add entries
--
INSERT INTO binbogami.entries (id, amount, description, book_id, category_id, location_id, created_by, created_at, updated_at, deleted_at) VALUES
('10000000-0000-4000-8000-000000000001', 9600.42, 'P90 5.7x28mm ammunition crates (5000 rounds)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-03 09:00:00', null, null),
('10000000-0000-4000-8000-000000000002', 399.54, 'C4 plastic explosives block for off-world gate destruction', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000004', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-06 10:07:00', null, null),
('10000000-0000-4000-8000-000000000003', 4143.56, 'Naquadah generator Mark II core refit and field capacitors', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000006', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-06 11:14:00', null, null),
('10000000-0000-4000-8000-000000000004', 3367.58, 'Ancient language translation tablets & parchment preservation', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000008', '68b329da-9893-4d34-9d6b-549302554020', '2026-01-09 12:21:00', null, null),
('10000000-0000-4000-8000-000000000005', 11053.66, 'Jaffa cakes supply box (Bulk import for Teal\'c)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000036', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-12 13:28:00', null, null),
('10000000-0000-4000-8000-000000000006', 10158.57, 'MALP telemetry sensor replacement array', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000012', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-12 14:35:00', '2026-01-15 15:35:00', null),
('10000000-0000-4000-8000-000000000007', -3128.02, 'Titanium-trinium alloy iris replacement blade', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000014', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-15 15:42:00', null, null),
('10000000-0000-4000-8000-000000000008', 1326.91, 'Symbiote suppressant serum vials (Dr. Fraiser)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000016', '68b329da-9893-4d34-9d6b-549302554020', '2026-01-18 16:49:00', null, '2026-02-02 20:49:00'),
('10000000-0000-4000-8000-000000000009', 6343.28, 'Staff weapon liquid naquadah energy cells recharge', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000018', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-18 17:56:00', null, null),
('10000000-0000-4000-8000-00000000000a', 471.21, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000046', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-21 18:03:00', null, null),
('10000000-0000-4000-8000-00000000000b', 3299.1, 'Sub-Level 28 Gate Room climate control filters', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000022', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-24 19:10:00', null, null),
('10000000-0000-4000-8000-00000000000c', 7592.7, 'ZPM energy output diagnostics analyzer hardware', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000024', '68b329da-9893-4d34-9d6b-549302554020', '2026-01-24 08:17:00', '2026-01-27 09:17:00', null),
('10000000-0000-4000-8000-00000000000d', 422.38, 'Asgard transporter sub-routine sensor calibration unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000026', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-27 09:24:00', null, null),
('10000000-0000-4000-8000-00000000000e', -735.99, 'Tok\'ra tunnel crystal growth accelerator liquid', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000002', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-30 10:31:00', null, null),
('10000000-0000-4000-8000-00000000000f', 9757.02, 'Kelownan naquadria safety containment vessel', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000032', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-30 11:38:00', null, null),
('10000000-0000-4000-8000-000000000010', 8185.5, 'Sub-Level 27 Briefing room coffee & donut catering', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000006', '68b329da-9893-4d34-9d6b-549302554020', '2026-02-02 12:45:00', null, '2026-02-17 16:45:00'),
('10000000-0000-4000-8000-000000000011', 3326.1, 'Replicator block disassembly laser unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000008', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-02-05 13:52:00', null, null),
('10000000-0000-4000-8000-000000000012', 8849.25, 'Goa\'uld hand device forcefield dampener', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000010', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-02-05 14:59:00', '2026-02-08 15:59:00', null),
('10000000-0000-4000-8000-000000000013', 12146.22, 'Unas treaty exchange iron tools and food rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000012', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-02-08 15:06:00', null, null),
('10000000-0000-4000-8000-000000000014', 122.32, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000042', '68b329da-9893-4d34-9d6b-549302554020', '2026-02-11 16:13:00', null, null),
('10000000-0000-4000-8000-000000000015', -2830.08, 'P3X-888 archaeological excavation brushes & grid tools', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-02-11 17:20:00', null, null),
('10000000-0000-4000-8000-000000000016', 10479.64, 'Tollan phase-shift technology research grant', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-02-14 18:27:00', null, null),
('10000000-0000-4000-8000-000000000017', 5120.25, 'GDO (Gate Division Opener) code transmitter battery pack', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000020', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-02-17 19:34:00', null, null),
('10000000-0000-4000-8000-000000000018', 2353.31, 'SGC Infirmary emergency trauma surgical kits', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000022', '68b329da-9893-4d34-9d6b-549302554020', '2026-02-17 08:41:00', '2026-02-20 09:41:00', '2026-03-04 12:41:00'),
('10000000-0000-4000-8000-000000000019', 14359.27, 'Vala\'s cargo salvage acquisition reimbursement', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000028', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-02-20 09:48:00', null, null),
('10000000-0000-4000-8000-00000000001a', 5065.5, 'Deep space radar antenna array replacement dish', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000026', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-02-23 10:55:00', null, null),
('10000000-0000-4000-8000-00000000001b', 1413.87, 'Alpha Site emergency evacuation shelter rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-02-23 11:02:00', null, null),
('10000000-0000-4000-8000-00000000001c', -383.67, 'NID unauthorized cloaking device prototype purchase', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000004', '68b329da-9893-4d34-9d6b-549302554020', '2026-02-26 12:09:00', null, null),
('10000000-0000-4000-8000-00000000001d', 12716.23, 'K-G-6 remote gate dialer maintenance parts', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000006', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-03-01 13:16:00', null, null),
('10000000-0000-4000-8000-00000000001e', 9065.8, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000038', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-03-01 14:23:00', '2026-03-04 15:23:00', null),
('10000000-0000-4000-8000-00000000001f', 12111.75, 'P90 5.7x28mm ammunition crates (5000 rounds)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000010', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-03-04 15:30:00', null, null),
('10000000-0000-4000-8000-000000000020', 10952.73, 'C4 plastic explosives block for off-world gate destruction', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000012', '68b329da-9893-4d34-9d6b-549302554020', '2026-03-07 16:37:00', null, '2026-03-22 20:37:00'),
('10000000-0000-4000-8000-000000000021', 8055.02, 'Naquadah generator Mark II core refit and field capacitors', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000014', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-03-07 17:44:00', null, null),
('10000000-0000-4000-8000-000000000022', 14597.41, 'Ancient language translation tablets & parchment preservation', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000016', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-03-10 18:51:00', null, null),
('10000000-0000-4000-8000-000000000023', -1355.94, 'Jaffa cakes supply box (Bulk import for Teal\'c)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000048', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-03-13 19:58:00', null, null),
('10000000-0000-4000-8000-000000000024', 8291.81, 'MALP telemetry sensor replacement array', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000020', '68b329da-9893-4d34-9d6b-549302554020', '2026-03-13 08:05:00', '2026-03-16 09:05:00', null),
('10000000-0000-4000-8000-000000000025', 12445.33, 'Titanium-trinium alloy iris replacement blade', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000022', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-03-16 09:12:00', null, null),
('10000000-0000-4000-8000-000000000026', 9287.33, 'Symbiote suppressant serum vials (Dr. Fraiser)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000024', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-03-19 10:19:00', null, null),
('10000000-0000-4000-8000-000000000027', 12929.06, 'Staff weapon liquid naquadah energy cells recharge', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000026', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-03-19 11:26:00', null, null),
('10000000-0000-4000-8000-000000000028', 8670.85, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000034', '68b329da-9893-4d34-9d6b-549302554020', '2026-03-22 12:33:00', null, '2026-04-06 16:33:00'),
('10000000-0000-4000-8000-000000000029', 10575.96, 'Sub-Level 28 Gate Room climate control filters', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000004', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-03-25 13:40:00', null, null),
('10000000-0000-4000-8000-00000000002a', -208.09, 'ZPM energy output diagnostics analyzer hardware', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000006', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-03-25 14:47:00', '2026-03-28 15:47:00', null),
('10000000-0000-4000-8000-00000000002b', 3437.78, 'Asgard transporter sub-routine sensor calibration unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000008', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-03-28 15:54:00', null, null),
('10000000-0000-4000-8000-00000000002c', 4358.58, 'Tok\'ra tunnel crystal growth accelerator liquid', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000010', '68b329da-9893-4d34-9d6b-549302554020', '2026-03-31 16:01:00', null, null),
('10000000-0000-4000-8000-00000000002d', 1219.88, 'Kelownan naquadria safety containment vessel', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000044', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-03-31 17:08:00', null, null),
('10000000-0000-4000-8000-00000000002e', 3511.04, 'Sub-Level 27 Briefing room coffee & donut catering', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000014', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-04-03 18:15:00', null, null),
('10000000-0000-4000-8000-00000000002f', 1537.5, 'Replicator block disassembly laser unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-04-06 19:22:00', null, null),
('10000000-0000-4000-8000-000000000030', 4187.65, 'Goa\'uld hand device forcefield dampener', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', '68b329da-9893-4d34-9d6b-549302554020', '2026-04-06 08:29:00', '2026-04-09 09:29:00', '2026-04-21 12:29:00'),
('10000000-0000-4000-8000-000000000031', -2243.11, 'Unas treaty exchange iron tools and food rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000020', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-04-09 09:36:00', null, null),
('10000000-0000-4000-8000-000000000032', 5488.36, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000030', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-04-12 10:43:00', null, null),
('10000000-0000-4000-8000-000000000033', 5568.46, 'P3X-888 archaeological excavation brushes & grid tools', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000024', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-04-12 11:50:00', null, null),
('10000000-0000-4000-8000-000000000034', 3162.37, 'Tollan phase-shift technology research grant', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000026', '68b329da-9893-4d34-9d6b-549302554020', '2026-04-15 12:57:00', null, null),
('10000000-0000-4000-8000-000000000035', 4022.99, 'GDO (Gate Division Opener) code transmitter battery pack', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-04-18 13:04:00', null, null),
('10000000-0000-4000-8000-000000000036', 14051.4, 'SGC Infirmary emergency trauma surgical kits', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000004', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-04-18 14:11:00', '2026-04-21 15:11:00', null),
('10000000-0000-4000-8000-000000000037', 9729.33, 'Vala\'s cargo salvage acquisition reimbursement', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000040', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-04-21 15:18:00', null, null),
('10000000-0000-4000-8000-000000000038', -2151.5, 'Deep space radar antenna array replacement dish', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000008', '68b329da-9893-4d34-9d6b-549302554020', '2026-04-24 16:25:00', null, '2026-05-09 20:25:00'),
('10000000-0000-4000-8000-000000000039', 2587.8, 'Alpha Site emergency evacuation shelter rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000010', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-04-24 17:32:00', null, null),
('10000000-0000-4000-8000-00000000003a', 10943.67, 'NID unauthorized cloaking device prototype purchase', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000012', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-04-27 18:39:00', null, null),
('10000000-0000-4000-8000-00000000003b', 2471.95, 'K-G-6 remote gate dialer maintenance parts', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000014', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-04-30 19:46:00', null, null),
('10000000-0000-4000-8000-00000000003c', 5707.35, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000050', '68b329da-9893-4d34-9d6b-549302554020', '2026-04-30 08:53:00', '2026-05-03 09:53:00', null),
('10000000-0000-4000-8000-00000000003d', 14843.11, 'P90 5.7x28mm ammunition crates (5000 rounds)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000018', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-05-03 09:00:00', null, null),
('10000000-0000-4000-8000-00000000003e', 9609.0, 'C4 plastic explosives block for off-world gate destruction', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000020', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-05-06 10:07:00', null, null),
('10000000-0000-4000-8000-00000000003f', -1971.48, 'Naquadah generator Mark II core refit and field capacitors', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000022', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-05-06 11:14:00', null, null),
('10000000-0000-4000-8000-000000000040', 10277.1, 'Ancient language translation tablets & parchment preservation', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000024', '68b329da-9893-4d34-9d6b-549302554020', '2026-05-09 12:21:00', null, '2026-05-24 16:21:00'),
('10000000-0000-4000-8000-000000000041', 12646.71, 'Jaffa cakes supply box (Bulk import for Teal\'c)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000036', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-05-12 13:28:00', null, null),
('10000000-0000-4000-8000-000000000042', 11645.6, 'MALP telemetry sensor replacement array', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000002', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-05-12 14:35:00', '2026-05-15 15:35:00', null),
('10000000-0000-4000-8000-000000000043', 3454.99, 'Titanium-trinium alloy iris replacement blade', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000004', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-05-15 15:42:00', null, null),
('10000000-0000-4000-8000-000000000044', 505.7, 'Symbiote suppressant serum vials (Dr. Fraiser)', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000006', '68b329da-9893-4d34-9d6b-549302554020', '2026-05-18 16:49:00', null, null),
('10000000-0000-4000-8000-000000000045', 4748.91, 'Staff weapon liquid naquadah energy cells recharge', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000008', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-05-18 17:56:00', null, null),
('10000000-0000-4000-8000-000000000046', -973.71, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000046', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-05-21 18:03:00', null, null),
('10000000-0000-4000-8000-000000000047', 3184.47, 'Sub-Level 28 Gate Room climate control filters', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000012', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-05-24 19:10:00', null, null),
('10000000-0000-4000-8000-000000000048', 14145.07, 'ZPM energy output diagnostics analyzer hardware', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000014', '68b329da-9893-4d34-9d6b-549302554020', '2026-05-24 08:17:00', '2026-05-27 09:17:00', '2026-06-08 12:17:00'),
('10000000-0000-4000-8000-000000000049', 13148.61, 'Asgard transporter sub-routine sensor calibration unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-05-27 09:24:00', null, null),
('10000000-0000-4000-8000-00000000004a', 4737.3, 'Tok\'ra tunnel crystal growth accelerator liquid', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-05-30 10:31:00', null, null),
('10000000-0000-4000-8000-00000000004b', 9840.19, 'Kelownan naquadria safety containment vessel', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000032', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-05-30 11:38:00', null, null),
('10000000-0000-4000-8000-00000000004c', 5949.59, 'Sub-Level 27 Briefing room coffee & donut catering', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000022', '68b329da-9893-4d34-9d6b-549302554020', '2026-06-02 12:45:00', null, null),
('10000000-0000-4000-8000-00000000004d', -3205.19, 'Replicator block disassembly laser unit', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000024', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-06-05 13:52:00', null, null),
('10000000-0000-4000-8000-00000000004e', 6896.31, 'Goa\'uld hand device forcefield dampener', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000026', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-06-05 14:59:00', '2026-06-08 15:59:00', null),
('10000000-0000-4000-8000-00000000004f', 3991.58, 'Unas treaty exchange iron tools and food rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-06-08 15:06:00', null, null),
('10000000-0000-4000-8000-000000000050', 3718.25, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000042', '68b329da-9893-4d34-9d6b-549302554020', '2026-06-11 16:13:00', null, '2026-06-26 20:13:00'),
('10000000-0000-4000-8000-000000000051', 8431.49, 'P3X-888 archaeological excavation brushes & grid tools', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000006', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-06-11 17:20:00', null, null),
('10000000-0000-4000-8000-000000000052', 3959.56, 'Tollan phase-shift technology research grant', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000008', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-06-14 18:27:00', null, null),
('10000000-0000-4000-8000-000000000053', 8779.18, 'GDO (Gate Division Opener) code transmitter battery pack', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000010', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-06-17 19:34:00', null, null),
('10000000-0000-4000-8000-000000000054', -3147.49, 'SGC Infirmary emergency trauma surgical kits', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000012', '68b329da-9893-4d34-9d6b-549302554020', '2026-06-17 08:41:00', '2026-06-20 09:41:00', null),
('10000000-0000-4000-8000-000000000055', 6006.02, 'Vala\'s cargo salvage acquisition reimbursement', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000028', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-06-20 09:48:00', null, null),
('10000000-0000-4000-8000-000000000056', 3309.33, 'Deep space radar antenna array replacement dish', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000016', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-06-23 10:55:00', null, null),
('10000000-0000-4000-8000-000000000057', 14963.13, 'Alpha Site emergency evacuation shelter rations', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000018', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-06-23 11:02:00', null, null),
('10000000-0000-4000-8000-000000000058', 7655.16, 'NID unauthorized cloaking device prototype purchase', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000020', '68b329da-9893-4d34-9d6b-549302554020', '2026-06-26 12:09:00', null, '2026-07-11 16:09:00'),
('10000000-0000-4000-8000-000000000059', 1386.37, 'K-G-6 remote gate dialer maintenance parts', '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000022', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-06-29 13:16:00', null, null),
('10000000-0000-4000-8000-00000000005a', 730.57, null, '7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000038', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-06-29 14:23:00', '2026-07-02 15:23:00', null),
('10000000-0000-4000-8000-00000000005b', 1667.0, 'P90 5.7x28mm ammunition crates (5000 rounds)', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000014', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-01-03 15:00:00', null, null),
('10000000-0000-4000-8000-00000000005c', 9421.0, 'C4 plastic explosives block for off-world gate destruction', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-01-06 16:07:00', null, null),
('10000000-0000-4000-8000-00000000005d', 11886.39, 'Naquadah generator Mark II core refit and field capacitors', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-06 17:14:00', null, null),
('10000000-0000-4000-8000-00000000005e', 6346.85, 'Ancient language translation tablets & parchment preservation', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000020', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-09 18:21:00', null, null),
('10000000-0000-4000-8000-00000000005f', 976.33, 'Jaffa cakes supply box (Bulk import for Teal\'c)', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000030', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-01-12 19:28:00', null, null),
('10000000-0000-4000-8000-000000000060', 5739.75, 'MALP telemetry sensor replacement array', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000024', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-01-12 08:35:00', '2025-01-15 09:35:00', null),
('10000000-0000-4000-8000-000000000061', -3486.62, 'Titanium-trinium alloy iris replacement blade', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000026', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-15 09:42:00', null, null),
('10000000-0000-4000-8000-000000000062', 7948.49, 'Symbiote suppressant serum vials (Dr. Fraiser)', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-18 10:49:00', null, '2025-02-02 14:49:00'),
('10000000-0000-4000-8000-000000000063', 14566.9, 'Staff weapon liquid naquadah energy cells recharge', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000004', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-01-18 11:56:00', null, null),
('10000000-0000-4000-8000-000000000064', 12915.18, null, '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000040', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-01-21 12:03:00', null, null),
('10000000-0000-4000-8000-000000000065', 196.93, 'Sub-Level 28 Gate Room climate control filters', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000008', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-24 13:10:00', null, null),
('10000000-0000-4000-8000-000000000066', 10817.81, 'ZPM energy output diagnostics analyzer hardware', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000010', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-24 14:17:00', '2025-01-27 15:17:00', null),
('10000000-0000-4000-8000-000000000067', 10233.61, 'Asgard transporter sub-routine sensor calibration unit', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000012', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-01-27 15:24:00', null, null),
('10000000-0000-4000-8000-000000000068', -1902.55, 'Tok\'ra tunnel crystal growth accelerator liquid', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000014', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-01-30 16:31:00', null, null),
('10000000-0000-4000-8000-000000000069', 4020.71, 'Kelownan naquadria safety containment vessel', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000050', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-30 17:38:00', null, null),
('10000000-0000-4000-8000-00000000006a', 9623.4, 'Sub-Level 27 Briefing room coffee & donut catering', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000018', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-02-02 18:45:00', null, '2025-02-17 22:45:00'),
('10000000-0000-4000-8000-00000000006b', 1695.49, 'Replicator block disassembly laser unit', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000020', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-02-05 19:52:00', null, null),
('10000000-0000-4000-8000-00000000006c', 6535.61, 'Goa\'uld hand device forcefield dampener', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000022', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-02-05 08:59:00', '2025-02-08 09:59:00', null),
('10000000-0000-4000-8000-00000000006d', 6819.51, 'Unas treaty exchange iron tools and food rations', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000024', '68b329da-9893-4d34-9d6b-549302554020', '2025-02-08 09:06:00', null, null),
('10000000-0000-4000-8000-00000000006e', 14308.39, null, '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000036', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-02-11 10:13:00', null, null),
('10000000-0000-4000-8000-00000000006f', -3071.69, 'P3X-888 archaeological excavation brushes & grid tools', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000002', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-02-11 11:20:00', null, null),
('10000000-0000-4000-8000-000000000070', 3969.25, 'Tollan phase-shift technology research grant', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000004', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-02-14 12:27:00', null, null),
('10000000-0000-4000-8000-000000000071', 7521.28, 'GDO (Gate Division Opener) code transmitter battery pack', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000006', '68b329da-9893-4d34-9d6b-549302554020', '2025-02-17 13:34:00', null, null),
('10000000-0000-4000-8000-000000000072', 2700.31, 'SGC Infirmary emergency trauma surgical kits', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000008', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-02-17 14:41:00', '2025-02-20 15:41:00', '2025-03-04 18:41:00'),
('10000000-0000-4000-8000-000000000073', 13691.6, 'Vala\'s cargo salvage acquisition reimbursement', '5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000046', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-02-20 15:48:00', null, null),
('10000000-0000-4000-8000-000000000074', 13061.02, 'Deep space radar antenna array replacement dish', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000013', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-01-04 16:00:00', null, null),
('10000000-0000-4000-8000-000000000075', 4494.21, 'Alpha Site emergency evacuation shelter rations', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000015', '8d90ab1c-2345-5678-9012-bcdefa234567', '2026-01-04 17:07:00', null, null),
('10000000-0000-4000-8000-000000000076', 9593.27, 'NID unauthorized cloaking device prototype purchase', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000017', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-07 18:14:00', null, null),
('10000000-0000-4000-8000-000000000077', 9144.33, 'K-G-6 remote gate dialer maintenance parts', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000019', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-10 19:21:00', null, null),
('10000000-0000-4000-8000-000000000078', 2313.77, 'Chulak rebel Jaffa armor repair forge supplies', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000031', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-01-10 08:28:00', null, null),
('10000000-0000-4000-8000-000000000079', 11443.6, 'P90 5.7x28mm ammunition crates (5000 rounds)', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000023', '8d90ab1c-2345-5678-9012-bcdefa234567', '2026-01-13 09:35:00', '2026-01-16 10:35:00', null),
('10000000-0000-4000-8000-00000000007a', -1910.86, 'C4 plastic explosives block for off-world gate destruction', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000025', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-16 10:42:00', null, null),
('10000000-0000-4000-8000-00000000007b', 11684.93, 'Naquadah generator Mark II core refit and field capacitors', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000001', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-16 11:49:00', null, '2026-01-31 15:49:00'),
('10000000-0000-4000-8000-00000000007c', 7967.05, 'Ancient language translation tablets & parchment preservation', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000003', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-01-19 12:56:00', null, null),
('10000000-0000-4000-8000-00000000007d', 33.56, null, '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000041', '8d90ab1c-2345-5678-9012-bcdefa234567', '2026-01-22 13:03:00', null, null),
('10000000-0000-4000-8000-00000000007e', 4879.24, 'MALP telemetry sensor replacement array', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000007', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-22 14:10:00', null, null),
('10000000-0000-4000-8000-00000000007f', 316.66, 'Titanium-trinium alloy iris replacement blade', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000009', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-25 15:17:00', '2026-01-28 16:17:00', null),
('10000000-0000-4000-8000-000000000080', 13938.25, 'Symbiote suppressant serum vials (Dr. Fraiser)', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000011', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2026-01-28 16:24:00', null, null),
('10000000-0000-4000-8000-000000000081', -3081.59, 'Staff weapon liquid naquadah energy cells recharge', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', '1a2b3c4d-5e6f-4012-9345-6789abcdef01', 'e0000000-0000-4000-8000-000000000013', '8d90ab1c-2345-5678-9012-bcdefa234567', '2026-01-28 17:31:00', null, null),
('10000000-0000-4000-8000-000000000082', 12479.19, 'FRED transport vehicle all-terrain tire set', '9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f', 'd4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9', 'e0000000-0000-4000-8000-000000000027', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-31 18:38:00', null, null),
('10000000-0000-4000-8000-000000000083', 4630.02, 'Sub-Level 28 Gate Room climate control filters', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000002', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-04 19:00:00', null, null),
('10000000-0000-4000-8000-000000000084', 892.43, 'ZPM energy output diagnostics analyzer hardware', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000004', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-04 08:07:00', null, null),
('10000000-0000-4000-8000-000000000085', 13173.19, 'Asgard transporter sub-routine sensor calibration unit', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000006', '68b329da-9893-4d34-9d6b-549302554020', '2024-01-07 09:14:00', null, null),
('10000000-0000-4000-8000-000000000086', 14205.57, 'Tok\'ra tunnel crystal growth accelerator liquid', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000008', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-10 10:21:00', null, null),
('10000000-0000-4000-8000-000000000087', 1307.66, 'Kelownan naquadria safety containment vessel', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000046', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-10 11:28:00', null, null),
('10000000-0000-4000-8000-000000000088', 7302.71, 'Sub-Level 27 Briefing room coffee & donut catering', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000012', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-13 12:35:00', '2024-01-16 13:35:00', null),
('10000000-0000-4000-8000-000000000089', -288.78, 'Replicator block disassembly laser unit', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000014', '68b329da-9893-4d34-9d6b-549302554020', '2024-01-16 13:42:00', null, null),
('10000000-0000-4000-8000-00000000008a', 11415.02, 'Goa\'uld hand device forcefield dampener', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-16 14:49:00', null, '2024-01-31 18:49:00'),
('10000000-0000-4000-8000-00000000008b', 11493.37, 'Unas treaty exchange iron tools and food rations', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2024-01-19 15:56:00', null, null),
('10000000-0000-4000-8000-00000000008c', 1947.66, null, '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000032', '7c8f9a0b-1234-4567-8901-abcdef123456', '2024-01-22 16:03:00', null, null),
('10000000-0000-4000-8000-00000000008d', 7142.35, 'P3X-888 archaeological excavation brushes & grid tools', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000022', '68b329da-9893-4d34-9d6b-549302554020', '2024-01-22 17:10:00', null, null),
('10000000-0000-4000-8000-00000000008e', 8258.31, 'Tollan phase-shift technology research grant', '8a7b6c5d-4e3f-4a1b-8c9d-8e7f6a5b4c3d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000024', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-25 18:17:00', '2024-01-28 19:17:00', null),
('10000000-0000-4000-8000-00000000008f', 3994.22, 'GDO (Gate Division Opener) code transmitter battery pack', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000014', '68b329da-9893-4d34-9d6b-549302554020', '2026-01-04 19:00:00', null, null),
('10000000-0000-4000-8000-000000000090', 13089.68, 'SGC Infirmary emergency trauma surgical kits', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000016', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-04 08:07:00', null, null),
('10000000-0000-4000-8000-000000000091', 6361.49, 'Vala\'s cargo salvage acquisition reimbursement', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000018', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-07 09:14:00', null, null),
('10000000-0000-4000-8000-000000000092', 3196.68, 'Deep space radar antenna array replacement dish', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000020', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-10 10:21:00', null, null),
('10000000-0000-4000-8000-000000000093', 8100.96, 'Alpha Site emergency evacuation shelter rations', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000034', '68b329da-9893-4d34-9d6b-549302554020', '2026-01-10 11:28:00', null, null),
('10000000-0000-4000-8000-000000000094', 10955.72, 'NID unauthorized cloaking device prototype purchase', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000024', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2026-01-13 12:35:00', '2026-01-16 13:35:00', null),
('10000000-0000-4000-8000-000000000095', -743.97, 'K-G-6 remote gate dialer maintenance parts', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000026', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2026-01-16 13:42:00', null, null),
('10000000-0000-4000-8000-000000000096', 4692.95, 'Chulak rebel Jaffa armor repair forge supplies', '3b2a1c0d-9e8f-4a6b-8c4d-3e2f1a0b9c8d', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000002', '7c8f9a0b-1234-4567-8901-abcdef123456', '2026-01-16 14:49:00', null, '2026-01-31 18:49:00'),
('10000000-0000-4000-8000-000000000097', 14927.36, 'P90 5.7x28mm ammunition crates (5000 rounds)', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000034', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-03 15:00:00', null, '2025-01-13 17:00:00'),
('10000000-0000-4000-8000-000000000098', 9756.92, 'C4 plastic explosives block for off-world gate destruction', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000036', '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab', '2025-01-06 16:07:00', null, '2025-01-16 18:07:00'),
('10000000-0000-4000-8000-000000000099', 6585.55, 'Naquadah generator Mark II core refit and field capacitors', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000038', 'aff84550-b21f-11ee-8ac0-5ab75f0c1cab', '2025-01-06 17:14:00', null, '2025-01-16 19:14:00'),
('10000000-0000-4000-8000-00000000009a', 7775.7, 'Ancient language translation tablets & parchment preservation', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697', 'e0000000-0000-4000-8000-000000000040', '7c8f9a0b-1234-4567-8901-abcdef123456', '2025-01-09 18:21:00', null, '2025-01-19 20:21:00'),
('10000000-0000-4000-8000-00000000009b', 1837.04, 'Jaffa cakes supply box (Bulk import for Teal\'c)', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', '01234567-89ab-4cde-a012-34567890abcd', 'e0000000-0000-4000-8000-000000000042', '68b329da-9893-4d34-9d6b-549302554020', '2025-01-12 19:28:00', null, '2025-01-22 21:28:00'),
('10000000-0000-4000-8000-00000000009c', 3389.84, 'MALP telemetry sensor replacement array', '4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', 'e0000000-0000-4000-8000-000000000039', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2024-01-02 08:00:00', null, '2024-01-12 10:00:00'),
('10000000-0000-4000-8000-00000000009d', 5087.83, 'Titanium-trinium alloy iris replacement blade', '4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', 'e0000000-0000-4000-8000-000000000041', '8d90ab1c-2345-5678-9012-bcdefa234567', '2024-01-05 09:07:00', null, '2024-01-15 11:07:00'),
('10000000-0000-4000-8000-00000000009e', 8834.92, 'Symbiote suppressant serum vials (Dr. Fraiser)', '4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', 'e0000000-0000-4000-8000-000000000043', '05e7257a-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-08 10:14:00', null, '2024-01-18 12:14:00'),
('10000000-0000-4000-8000-00000000009f', 3470.97, 'Staff weapon liquid naquadah energy cells recharge', '4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', 'e0000000-0000-4000-8000-000000000045', '2b63b228-b21c-11ee-9a7a-5ab75f0c1cab', '2024-01-08 11:21:00', null, '2024-01-18 13:21:00'),
('10000000-0000-4000-8000-0000000000a0', 3322.76, 'FRED transport vehicle all-terrain tire set', '4c3d2e1f-0a9b-4c7d-8e5f-4a3b2c1d0e9f', 'fedcba98-7654-4321-8fed-cba987654321', 'e0000000-0000-4000-8000-000000000047', 'c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b', '2024-01-11 12:28:00', null, '2024-01-21 14:28:00');

--
-- Add receipts
--
INSERT INTO binbogami.receipts (id, file_path, file_name, mime_type, processor, raw_data, status, error, processed_at, created_by, created_at, updated_at, deleted_at) VALUES
(
    'a0000000-0000-4000-8000-000000000001',
    '/var/uploads/receipts/2026/01/sg1_ammo_invoice_001.png',
    'sg1_ammo_invoice_001.png',
    'image/png',
    'ocr',
    'STARGATE COMMAND -- PROCUREMENT INVOICE\n\nCLASSIFICATION: CONFIDENTIAL\nDOCUMENT NO:    SGC-INV-2026-0001\nDATE:           January 03, 2026\n\nSUPPLIER:       Colt Defense LLC, Hartford CT 06101\nDELIVERED TO:   Gate Room Sub-Level 28, Cheyenne Mountain\n\nITEM   DESCRIPTION                              QTY    UNIT     TOTAL\n-----  ---------------------------------------  -----  -------  ----------\n001    5.7x28mm FN P90 Ball ammunition          5000   $1.92    $9,600.00\n002    P90 50-round translucent magazine         1     $0.42    $0.42\n\nSUBTOTAL:                                                       $9,600.42\nTAX (EXEMPT - GOVT):                                            $0.00\nTOTAL DUE:                                                      $9,600.42\n\nAUTHORISED BY: Major Samantha Carter\nRECEIVED BY:   Sergeant Walter Harriman\n\nEND OF INVOICE',
    2,
    NULL,
    '2026-01-03 09:22:00',
    '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab',
    '2026-01-03 09:15:00',
    '2026-01-03 09:22:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000002',
    '/var/uploads/receipts/2026/01/naquadah_generator_refit_receipt.png',
    'naquadah_generator_refit_receipt.png',
    'image/png',
    'ai',
    'AREA 51 -- GROOM LAKE ADVANCED TECHNOLOGY DIVISION\n\nCLASSIFICATION: TOP SECRET / SCI\nWORK ORDER NO:  A51-WO-2026-0047\nDATE:           January 06, 2026\n\nCLIENT:         Stargate Command (SGC), Cheyenne Mountain\nTECHNICIAN:     Dr. Bill Lee, Applied Sciences\n\nSERVICES RENDERED\n-----------------\nNaquadah Generator Mark II\n  - Core capacitor bank replacement (x6)     $1,840.00\n  - Field energy regulator recalibration        $920.00\n  - Naquadah fuel cell recharge (partial)     $1,383.56\n\nPARTS\n-----\nMk-II Capacitor array (genuine SGC spec)       $985.00 *\n* No commercial equivalent exists.\n\nTOTAL LABOUR + PARTS:                         $4,143.56\nGOVERNMENT ACCOUNT CHARGE:\n  ACCT: SGC-FINANCE-2026\n\nSIGNED: Dr. Bill Lee             DATE: 2026-01-06\n        Janet Fraiser (witness)  DATE: 2026-01-06\n\nEND OF WORK ORDER',
    2,
    NULL,
    '2026-01-06 11:44:00',
    '7c8f9a0b-1234-4567-8901-abcdef123456',
    '2026-01-06 11:30:00',
    '2026-01-06 11:44:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000003',
    '/var/uploads/receipts/2026/01/malp_sensor_array_po.pdf',
    'malp_sensor_array_po.pdf',
    'application/pdf',
    'ai',
    'PENTAGON -- HOMEWORLD COMMAND\nDEEP SPACE OPERATIONS PROCUREMENT\n\nPURCHASE ORDER NO:  HWC-PO-2026-0088\nDATE:               January 12, 2026\n\nVENDOR:    Raytheon Technologies, Integrated Defense Systems\nSHIP TO:   SGC Pentagon Liaison, 1400 Defense Pentagon, DC 20301\n\nLINE  DESCRIPTION                               QTY  UNIT PRICE   EXTENDED\n----  ----------------------------------------  ---  ----------   ----------\n1     MALP Telemetry Transceiver Module           2    $3,847.00    $7,694.00\n2     Long-range sensor antenna array (UHF)       1    $1,912.57    $1,912.57\n3     Mounting hardware kit                       1      $552.00      $552.00\n\n                                         SUBTOTAL:               $10,158.57\n                                         TAX (EXEMPT):                $0.00\n                                         TOTAL:                  $10,158.57\n\nFUND CODE:    DST-COVER-STORY\nAPPROVED BY:  General George Hammond\n              Teal\'c (Equipment Specialist)\n\nEND OF PURCHASE ORDER',
    2,
    NULL,
    '2026-01-15 15:40:00',
    'aff84550-b21f-11ee-8ac0-5ab75f0c1cab',
    '2026-01-12 14:50:00',
    '2026-01-15 15:40:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000004',
    '/var/uploads/receipts/2026/01/iris_blade_workshop_invoice.png',
    'iris_blade_workshop_invoice.png',
    'image/png',
    'ocr',
    'SGC INTERNAL WORKSHOP -- SUB-LEVEL 11\nFABRICATION AND MATERIALS INVOICE\n\nJOB REF:    SGC-FAB-2026-0019\nDATE:       January 15, 2026\n\nREQUESTED BY:  Colonel Jack O\'Neill\nJOB DESC:      Titanium-trinium alloy iris replacement blade\n               (Gate Room Sub-Level 28)\n\nMATERIALS\n---------\nTitanium Grade 5 billet (18 kg)         $1,240.00\nTrinium alloy composite inlay (4 kg)      $980.00\nCNC precision machining (14 h)            $420.00\nQuality assurance inspection              $215.00\n\nADJUSTMENT\n----------\nCredit -- returned titanium scrap         -$3,128.02 *\n* Net credit issued per SGC recycling programme.\n\nNET AMOUNT:                              -$3,128.02\n\nAUTHORISED: Dr. Janet Fraiser (Safety)\n            Chief Sgt. Siler (Engineering)\n\nEND OF INVOICE',
    2,
    NULL,
    '2026-01-15 16:18:00',
    '7c8f9a0b-1234-4567-8901-abcdef123456',
    '2026-01-15 16:00:00',
    '2026-01-15 16:18:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000005',
    '/var/uploads/receipts/2026/01/staff_weapon_recharge_receipt.jpg',
    'staff_weapon_recharge_receipt.jpg',
    'image/jpeg',
    'ocr',
    'PROMETHEUS HANGAR -- NEVADA DRY LAKE AIRBASE\nWEAPONS SYSTEMS MAINTENANCE RECEIPT\n\nRECEIPT NO:  PRO-WPN-2026-0033\nDATE:        January 18, 2026\n\nUNIT:        SG-1 Off-world Team\nTECH:        Cameron Mitchell (Weapons Cert. Level 4)\n\nSERVICES\n--------\nStaff weapon plasma discharge cell inspection (x8)    $480.00\nLiquid naquadah energy cell recharge (x8 cells)     $5,440.00\nCell integrity pressure test and seal                 $312.00\nStorage rack re-magnetisation                         $111.28\n\nTOTAL:                                              $6,343.28\n\nCHARGED TO:  SGC-FIN / Mission Supplies / 2026\n\nSIGNATURE:   Teal\'c\n             (First Prime, rtd.  --  SGC Equipment Advisor)\n\nEND OF RECEIPT',
    2,
    NULL,
    '2026-01-18 18:29:00',
    '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab',
    '2026-01-18 18:10:00',
    '2026-01-18 18:29:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000006',
    '/var/uploads/receipts/2026/01/gate_room_hvac_filters.png',
    'gate_room_hvac_filters.png',
    'image/png',
    'ai',
    'CHEYENNE MOUNTAIN FACILITIES MANAGEMENT\nSUPPLY AND MAINTENANCE RECEIPT\n\nRECEIPT NO:  CMX-FAC-2026-0144\nDATE:        January 24, 2026\nLOCATION:   Sub-Level 28 -- Gate Room HVAC Unit 3\n\nSERVICE PERFORMED BY:  Base Engineering (Sgt. Siler)\n\nITEMS SUPPLIED\n--------------\nHEPA filter cartridge H14 grade (x12)          $1,320.00\nActivated carbon pre-filter roll (5 m)           $480.00\nUV-C germicidal lamp replacement (x4)            $560.00\nSeal gasket set for unit CMX-28-3                $214.00\nLabour -- filter change-out (3 h)                $725.10\n\nTOTAL:                                         $3,299.10\n\nNOTE: Filters replaced on 15-day emergency schedule\ndue to naquadah particulate contamination event\nfollowing P3X-888 gate activation on 2026-01-20.\n\nSIGNED: Sgt. Siler           DATE: 2026-01-24\n\nEND OF RECEIPT',
    2,
    NULL,
    '2026-01-24 19:41:00',
    '7c8f9a0b-1234-4567-8901-abcdef123456',
    '2026-01-24 19:25:00',
    '2026-01-24 19:41:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000007',
    '/var/uploads/receipts/2026/02/replicator_laser_unit_receipt.png',
    'replicator_laser_unit_receipt.png',
    'image/png',
    'ocr',
    'STARGATE COMMAND -- ADVANCED WEAPONS RESEARCH\nEQUIPMENT PROCUREMENT RECEIPT\n\nRECEIPT NO:  SGC-AWR-2026-0055\nDATE:        February 05, 2026\n\nVENDOR:      Lockheed Advanced Development (Skunk Works)\nDELIVERED:   Tok\'ra Tunnels -- Revanna Outpost\n\nDESCRIPTION\n-----------\nAnti-Replicator Laser Disassembly Unit (Mk I)\n  - High-frequency phased pulse emitter\n  - Targeting reticle and quantum-lock calibration\n  - Carrying case (titanium-lined, EMP-shielded)\n\nUNIT PRICE:    $3,326.10\nQUANTITY:     1\nTOTAL:         $3,326.10\n\nAUTHORISATION\n-------------\nRequested by:  Dr. Daniel Jackson\nApproved by:   Colonel Jack O\'Neill\nFund code:     SGC-ARTIFACT-RESEARCH-2026\n\nEND OF RECEIPT',
    2,
    NULL,
    '2026-02-05 14:28:00',
    '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab',
    '2026-02-05 14:10:00',
    '2026-02-05 14:28:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000008',
    '/var/uploads/receipts/2026/02/gdo_battery_pack_receipt.jpg',
    'gdo_battery_pack_receipt.jpg',
    'image/jpeg',
    'ocr',
    NULL,
    3,
    'tesseract failed to read blurred scan from P3X-888 field terminal',
    '2026-02-17 19:52:00',
    '7c8f9a0b-1234-4567-8901-abcdef123456',
    '2026-02-17 19:50:00',
    '2026-02-17 19:52:00',
    null
),
(
    'a0000000-0000-4000-8000-000000000009',
    '/var/uploads/receipts/2026/03/kgg6_dialer_parts_invoice.png',
    'kgg6_dialer_parts_invoice.png',
    'image/png',
    'ocr',
    NULL,
    0,
    NULL,
    NULL,
    '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab',
    '2026-03-01 13:30:00',
    null,
    null
),
(
    'a0000000-0000-4000-8000-00000000000a',
    '/var/uploads/receipts/2026/03/iris_blade_second_replacement.pdf',
    'iris_blade_second_replacement.pdf',
    'application/pdf',
    'ai',
    NULL,
    1,
    NULL,
    NULL,
    '1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab',
    '2026-03-16 09:30:00',
    '2026-03-16 09:31:00',
    null
);
