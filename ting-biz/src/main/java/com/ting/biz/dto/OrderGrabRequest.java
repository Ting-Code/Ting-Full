package com.ting.biz.dto;

import jakarta.validation.constraints.NotNull;
import lombok.Data;

@Data
public class OrderGrabRequest {
    @NotNull
    private Long orderId;
}
