package com.ting.biz.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import lombok.Data;

@Data
public class OrderPreviewRequest {

    @NotBlank
    private String fromAddress;
    @NotBlank
    private String toAddress;
    @NotNull
    private Double fromLat;
    @NotNull
    private Double fromLng;
    @NotNull
    private Double toLat;
    @NotNull
    private Double toLng;
}
