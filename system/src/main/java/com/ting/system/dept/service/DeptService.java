package com.ting.system.dept.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.security.SecurityUtils;
import com.ting.common.core.result.ErrorCode;
import com.ting.system.auth.service.PermissionService;
import com.ting.system.dept.dto.DeptNode;
import com.ting.system.dept.dto.DeptSaveRequest;
import com.ting.system.dept.entity.SysDept;
import com.ting.system.dept.mapper.SysDeptMapper;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.HashSet;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;
import java.util.stream.Stream;

/**
 * 部门是一棵树。ancestors 存从根到父的路径（如 0,1,2），查下级、改上级都靠它。
 */
@Service
@RequiredArgsConstructor
public class DeptService {

    private static final long ROOT = 0L;

    private final SysDeptMapper deptMapper;
    private final SysUserMapper userMapper;
    private final PermissionService permissionService;

    /**
     * 按名称或状态筛选时，命中节点的上级也一并返回，树形结构才完整。
     * 一律按数据范围过滤：范围外祖先保留但 disabled；{@code scoped} 保留兼容，已无实际差别。
     */
    @SuppressWarnings("unused")
    public List<DeptNode> tree(String name, Integer status, boolean scoped) {
        List<SysDept> all = deptMapper.selectList(Wrappers.<SysDept>lambdaQuery()
                .orderByAsc(SysDept::getSort, SysDept::getId));
        Set<Long> selectable = null;
        List<SysDept> candidates = all;
        DataScope scope = SecurityUtils.requireUser().dataScope();
        if (!scope.all()) {
            selectable = all.stream()
                    .map(SysDept::getId)
                    .filter(scope::allowsDept)
                    .collect(Collectors.toCollection(HashSet::new));
            Set<Long> keepScope = new HashSet<>(selectable);
            for (SysDept d : all) {
                if (selectable.contains(d.getId())) {
                    keepScope.addAll(parseAncestors(d.getAncestors()));
                }
            }
            candidates = all.stream().filter(d -> keepScope.contains(d.getId())).toList();
        }
        if (!StringUtils.hasText(name) && status == null) {
            return buildTree(candidates, selectable);
        }
        Map<Long, SysDept> byId = candidates.stream().collect(Collectors.toMap(SysDept::getId, d -> d));
        Set<Long> keep = candidates.stream()
                .filter(d -> !StringUtils.hasText(name) || d.getName().contains(name.trim()))
                .filter(d -> status == null || status.equals(d.getStatus()))
                .flatMap(d -> Stream.concat(Stream.of(d.getId()), parseAncestors(d.getAncestors()).stream()))
                .collect(Collectors.toSet());
        return buildTree(candidates.stream().filter(d -> keep.contains(d.getId()) && byId.containsKey(d.getId())).toList(),
                selectable);
    }

    /**
     * 部门及全部下级的编号，按部门筛用户时用。
     */
    public List<Long> selfAndDescendantIds(Long deptId) {
        List<Long> ids = new ArrayList<>();
        ids.add(deptId);
        deptMapper.selectDescendants(deptId).forEach(d -> ids.add(d.getId()));
        return ids;
    }

    public SysDept require(Long id) {
        SysDept dept = deptMapper.selectById(id);
        if (dept == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "部门不存在");
        }
        return dept;
    }

    @Transactional
    public Long create(DeptSaveRequest request) {
        requireParentWritable(request.parentId());
        String ancestors = ancestorsUnder(request.parentId());
        checkSiblingName(request.parentId(), request.name(), null);
        SysDept dept = new SysDept();
        apply(dept, request);
        dept.setAncestors(ancestors);
        deptMapper.insert(dept);
        // 「本部门及下级」的范围已展开成编号缓存，新增下级要重算
        permissionService.evictAll();
        return dept.getId();
    }

    @Transactional
    public void update(Long id, DeptSaveRequest request) {
        SysDept dept = requireWritable(id);
        if (id.equals(request.parentId())) {
            throw new BizException("上级部门不能是自己");
        }
        requireParentWritable(request.parentId());
        String newAncestors = ancestorsUnder(request.parentId());
        if (parseAncestors(newAncestors).contains(id)) {
            throw new BizException("不能把部门移到自己的下级下面");
        }
        checkSiblingName(request.parentId(), request.name(), id);

        String oldAncestors = dept.getAncestors();
        apply(dept, request);
        dept.setAncestors(newAncestors);
        deptMapper.updateById(dept);

        if (!newAncestors.equals(oldAncestors)) {
            String oldPrefix = oldAncestors + "," + id;
            String newPrefix = newAncestors + "," + id;
            for (SysDept child : deptMapper.selectDescendants(id)) {
                deptMapper.update(Wrappers.<SysDept>lambdaUpdate()
                        .set(SysDept::getAncestors, newPrefix + child.getAncestors().substring(oldPrefix.length()))
                        .eq(SysDept::getId, child.getId()));
            }
            permissionService.evictAll();
        }
    }

    @Transactional
    public void delete(Long id) {
        requireWritable(id);
        if (deptMapper.selectCount(Wrappers.<SysDept>lambdaQuery().eq(SysDept::getParentId, id)) > 0) {
            throw new BizException("请先删除下级部门");
        }
        if (userMapper.selectCount(Wrappers.<SysUser>lambdaQuery().eq(SysUser::getDeptId, id)) > 0) {
            throw new BizException("部门下还有用户，请先调走");
        }
        deptMapper.deleteById(id);
        permissionService.evictAll();
    }

    private SysDept requireWritable(Long id) {
        SysDept dept = require(id);
        if (!SecurityUtils.requireUser().dataScope().allowsDept(id)) {
            throw new BizException(ErrorCode.FORBIDDEN, "没有该部门的数据权限");
        }
        return dept;
    }

    /** 新建或移动时，上级必须在数据范围内；顶级部门仅「全部」可建 */
    private void requireParentWritable(Long parentId) {
        DataScope scope = SecurityUtils.requireUser().dataScope();
        if (scope.all()) {
            return;
        }
        if (parentId == null || parentId == ROOT) {
            throw new BizException(ErrorCode.FORBIDDEN, "只能在有数据权限的部门下新建或移动");
        }
        if (!scope.allowsDept(parentId)) {
            throw new BizException(ErrorCode.FORBIDDEN, "只能在有数据权限的部门下新建或移动");
        }
    }

    private String ancestorsUnder(Long parentId) {
        if (parentId == null || parentId == ROOT) {
            return String.valueOf(ROOT);
        }
        SysDept parent = deptMapper.selectById(parentId);
        if (parent == null) {
            throw new BizException("上级部门不存在");
        }
        return parent.getAncestors() + "," + parent.getId();
    }

    private void checkSiblingName(Long parentId, String name, Long excludeId) {
        long count = deptMapper.selectCount(Wrappers.<SysDept>lambdaQuery()
                .eq(SysDept::getParentId, parentId)
                .eq(SysDept::getName, name.trim())
                .ne(excludeId != null, SysDept::getId, excludeId));
        if (count > 0) {
            throw new BizException(ErrorCode.CONFLICT, "同级下已有同名部门");
        }
    }

    private static void apply(SysDept dept, DeptSaveRequest request) {
        dept.setParentId(request.parentId());
        dept.setName(request.name().trim());
        dept.setSort(request.sort());
        dept.setLeader(StringUtils.hasText(request.leader()) ? request.leader().trim() : null);
        dept.setPhone(StringUtils.hasText(request.phone()) ? request.phone().trim() : null);
        dept.setStatus(request.status());
    }

    private static List<Long> parseAncestors(String ancestors) {
        if (!StringUtils.hasText(ancestors)) {
            return List.of();
        }
        return Stream.of(ancestors.split(",")).map(Long::valueOf).filter(id -> id != ROOT).toList();
    }

    /**
     * @param selectableIds null 表示全部可选；否则不在集合内的节点保留但 disabled（祖先占位）
     */
    private static List<DeptNode> buildTree(List<SysDept> depts, Set<Long> selectableIds) {
        Map<Long, DeptNode> nodes = new LinkedHashMap<>();
        depts.stream()
                .sorted(Comparator.comparing(SysDept::getSort).thenComparing(SysDept::getId))
                .forEach(d -> {
                    boolean disabled = selectableIds != null && !selectableIds.contains(d.getId());
                    nodes.put(d.getId(), new DeptNode(d.getId(), d.getParentId(), d.getName(), d.getSort(),
                            d.getLeader(), d.getPhone(), d.getStatus(), d.getCreatedAt(), disabled, new ArrayList<>()));
                });
        List<DeptNode> roots = new ArrayList<>();
        for (DeptNode node : nodes.values()) {
            DeptNode parent = nodes.get(node.parentId());
            if (parent == null) {
                roots.add(node);
            } else {
                parent.children().add(node);
            }
        }
        return roots;
    }
}
