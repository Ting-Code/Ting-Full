ALTER TABLE user_auth
    ADD COLUMN face_enrolled TINYINT NOT NULL DEFAULT 0 COMMENT '1已建档人脸 0未建档' AFTER status,
    ADD COLUMN face_enrolled_at DATETIME NULL DEFAULT NULL AFTER face_enrolled;
