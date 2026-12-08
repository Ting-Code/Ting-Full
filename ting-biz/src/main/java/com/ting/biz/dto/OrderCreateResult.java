package com.ting.biz.dto;

import com.ting.biz.entity.RideOrder;
import lombok.Data;

import java.util.ArrayList;
import java.util.List;

@Data
public class OrderCreateResult {
    private RideOrder order;
    private List<Long> matchedDriverIds = new ArrayList<>();
    private int pushed;
}
