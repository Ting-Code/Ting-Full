package com.ting.system.dept.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.system.dept.entity.SysDept;
import org.apache.ibatis.annotations.Select;

import java.util.List;

public interface SysDeptMapper extends BaseMapper<SysDept> {

    /**
     * 所有下级部门（不含自己）：ancestors 里出现了这个编号的就是下级。
     */
    @Select("SELECT * FROM sys_dept WHERE deleted = 0 AND FIND_IN_SET(#{deptId}, ancestors)")
    List<SysDept> selectDescendants(Long deptId);
}
