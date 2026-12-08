package com.ting.user.service;

import com.ting.user.dto.TodayBusiness;
import org.springframework.stereotype.Component;

@Component
public class EmptyTodayBusinessProvider implements TodayBusinessProvider {

    @Override
    public TodayBusiness today(Long userId) {
        return new TodayBusiness();
    }
}
