package com.ting.biz.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import lombok.Data;

@Data
public class OrderCreateRequest {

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

    private String plateNo;
    private String carType;

    /** 可选备注 */
    private String remark;
}
