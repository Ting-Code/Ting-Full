package com.ting.biz.dto;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@NoArgsConstructor
@AllArgsConstructor
public class NearbyDriver {
    private Long driverId;
    /** 距上车点公里 */
    private double distanceKm;
}
