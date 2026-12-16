package com.ting.doc.doc.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.doc.doc.entity.DocProposal;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Update;

public interface DocProposalMapper extends BaseMapper<DocProposal> {

    @Update("""
            UPDATE doc_proposal
               SET status = #{status}
             WHERE id = #{id}
               AND status = 1
            """)
    int casStatus(@Param("id") Long id, @Param("status") int status);
}
