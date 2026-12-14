package com.ting.common.mybatis;

import com.baomidou.mybatisplus.core.handlers.MetaObjectHandler;
import com.ting.common.core.auth.CurrentUserIdSupplier;
import org.apache.ibatis.reflection.MetaObject;
import org.springframework.beans.factory.ObjectProvider;

import java.time.LocalDateTime;

/**
 * 插入、更新时自动填创建人、修改人和时间。
 */
public class AuditMetaObjectHandler implements MetaObjectHandler {

    private final ObjectProvider<CurrentUserIdSupplier> currentUser;

    public AuditMetaObjectHandler(ObjectProvider<CurrentUserIdSupplier> currentUser) {
        this.currentUser = currentUser;
    }

    @Override
    public void insertFill(MetaObject metaObject) {
        LocalDateTime now = LocalDateTime.now();
        Long userId = currentUserId();
        strictInsertFill(metaObject, "createdAt", LocalDateTime.class, now);
        strictInsertFill(metaObject, "updatedAt", LocalDateTime.class, now);
        strictInsertFill(metaObject, "createdBy", Long.class, userId);
        strictInsertFill(metaObject, "updatedBy", Long.class, userId);
        strictInsertFill(metaObject, "deleted", Integer.class, 0);
    }

    @Override
    public void updateFill(MetaObject metaObject) {
        setFieldValByName("updatedAt", LocalDateTime.now(), metaObject);
        setFieldValByName("updatedBy", currentUserId(), metaObject);
    }

    private Long currentUserId() {
        CurrentUserIdSupplier supplier = currentUser.getIfAvailable();
        return supplier == null ? null : supplier.currentUserId();
    }
}
