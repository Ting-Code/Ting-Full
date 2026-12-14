package com.ting.system.monitor.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("sys_oper_log")
public class SysOperLog {

    @TableId(type = IdType.ASSIGN_ID)
    private Long id;
    private Long userId;
    private String username;
    private String module;
    private String action;
    private String requestMethod;
    private String requestUri;
    private String handler;
    private String ip;
    private String userAgent;
    private String params;
    private Integer status;
    private String errorMsg;
    private Integer costMs;
    private String traceId;
    private LocalDateTime createdAt;
}
