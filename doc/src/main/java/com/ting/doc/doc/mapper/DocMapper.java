package com.ting.doc.doc.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.doc.doc.entity.Doc;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Update;

public interface DocMapper extends BaseMapper<Doc> {

    /**
     * 乐观锁更新：id + owner + 当前 version 同时命中才改正文并 version+1。
     */
    @Update("""
            UPDATE doc
               SET title = #{title},
                   body = #{body},
                   version = version + 1,
                   updated_at = NOW()
             WHERE id = #{id}
               AND owner_id = #{ownerId}
               AND version = #{version}
               AND deleted = 0
            """)
    @Update("""
            UPDATE doc
               SET deleted = 1,
                   updated_at = NOW()
             WHERE id = #{id}
               AND owner_id = #{ownerId}
               AND deleted = 0
            """)
    int softDeleteOwned(@Param("id") Long id, @Param("ownerId") Long ownerId);

    int updateOwnedVersion(
            @Param("id") Long id,
            @Param("ownerId") Long ownerId,
            @Param("version") Integer version,
            @Param("title") String title,
            @Param("body") String body);
}
