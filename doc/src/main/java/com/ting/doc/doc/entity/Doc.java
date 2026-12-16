package com.ting.doc.doc.entity;

import com.baomidou.mybatisplus.annotation.TableName;
import com.ting.common.mybatis.BaseEntity;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
@TableName("doc")
public class Doc extends BaseEntity {

    private Long ownerId;
    private String title;
    /** 公开访问短码：/p/{slug} */
    private String slug;
    /** HTML 正文 */
    private String body;
    private Integer version;
}
