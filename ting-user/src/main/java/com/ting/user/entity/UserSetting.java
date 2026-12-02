package com.ting.user.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("user_setting")
public class UserSetting {

    @TableId(type = IdType.AUTO)
    private Long id;
    private Long userId;
    /** JSON 字符串，如 {"autoAccept":false} */
    private String settings;
    private LocalDateTime createdAt;
    private LocalDateTime updatedAt;
}
