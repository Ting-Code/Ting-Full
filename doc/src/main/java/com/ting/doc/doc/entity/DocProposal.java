package com.ting.doc.doc.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("doc_proposal")
public class DocProposal {

    public static final int STATUS_PENDING = 1;
    public static final int STATUS_ACCEPTED = 2;
    public static final int STATUS_REJECTED = 3;

    @TableId(type = IdType.ASSIGN_ID)
    private Long id;
    private Long docId;
    private Long proposerId;
    private String newBody;
    private Integer baseVersion;
    private Integer status;
    private LocalDateTime createdAt;
}
