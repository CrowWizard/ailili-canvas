package repository

import (
 "errors"
 "testing"

 "github.com/CrowWizard/canvas/model"
 "gorm.io/gorm"
)

func imageOperationTestDB(t *testing.T)*gorm.DB{
 t.Helper();db:=billingTestDB(t)
 if err:=db.AutoMigrate(&model.CanvasProject{},&model.Flow{},&model.FlowVersion{},&model.ImageOperation{},&model.CanvasImageTask{},&model.StorageObjectRef{});err!=nil{t.Fatal(err)}
 return db
}
func imageOperationTestProject(t *testing.T,db *gorm.DB,userID string)(model.CanvasProject,model.Flow){
 t.Helper();project:=model.CanvasProject{ID:"project",UserID:userID,Title:"图片工具",WorkspaceData:`{}`,MetadataData:`{}`,CreatedAt:"2026-10-20T00:00:00Z",UpdatedAt:"2026-10-20T00:00:00Z"}
 flow:=model.Flow{ID:"flow",UserID:userID,ProjectID:project.ID,Name:project.Title,Data:`{"nodes":[{"id":"source","type":"image","metadata":{"storageKey":"server:source"}}],"connections":[]}`,CreatedAt:project.CreatedAt,UpdatedAt:project.UpdatedAt}
 savedProject,savedFlow,err:=saveCanvasProjectBundle(db,project,flow,0,nil);if err!=nil{t.Fatal(err)};return savedProject,savedFlow
}
func imageOperationTestRecords(userID string)(model.ImageOperation,model.CanvasImageTask){
 op:=model.ImageOperation{ID:"operation",UserID:userID,ProjectID:"project",FlowID:"flow",SourceNodeID:"source",ResultNodeIDs:[]string{"result"},Kind:"upscale",Execution:"image-edit",TaskID:"image-task",Status:"queued",Spec:model.ImageOperationSpec{Source:model.ImageOperationAsset{StorageKey:"server:source",MimeType:"image/png",Width:7,Height:5},Parameters:[]byte(`{"scale":2}`),FlowRevision:1},CreatedAt:"2026-10-20T00:00:00Z",Results:[]model.ImageOperationResult{}}
 task:=model.CanvasImageTask{ID:op.TaskID,UserID:userID,Source:"canvas",SourceID:op.ProjectID,NodeID:"result",Status:"queued"};return op,task
}
func TestImageOperationCASConflictCreatesNoTaskOrCharge(t *testing.T){
 db:=imageOperationTestDB(t);user:=billingTestUser(t,db,100);project,flow:=imageOperationTestProject(t,db,user.ID);op,task:=imageOperationTestRecords(user.ID)
 flow.Data=`{"nodes":[{"id":"source"},{"id":"result"}],"connections":[]}`
 if _,_,err:=commitImageOperationBundle(db,project,flow,0,op,&task,false);!errors.Is(err,ErrFlowRevisionConflict){t.Fatalf("error=%v; want CAS conflict",err)}
 for _,record:=range []any{&model.ImageOperation{},&model.CanvasImageTask{},&model.StorageObjectRef{},&model.BillingCharge{}}{var count int64;if err:=db.Model(record).Count(&count).Error;err!=nil||count!=0{t.Fatalf("conflict persisted %T count=%d error=%v",record,count,err)}}
 var stored model.Flow;if err:=db.First(&stored,"id = ?",flow.ID).Error;err!=nil||stored.Revision!=1{t.Fatalf("flow revision=%d error=%v",stored.Revision,err)}
 billingAssertBalance(t,db,user.ID,100,0)
}
func TestImageOperationTaskFailureRollsBackWholeFlowMutation(t *testing.T){
 db:=imageOperationTestDB(t);user:=billingTestUser(t,db,100);project,flow:=imageOperationTestProject(t,db,user.ID);op,task:=imageOperationTestRecords(user.ID)
 if err:=db.Create(&task).Error;err!=nil{t.Fatal(err)}
 flow.Data=`{"nodes":[{"id":"source"},{"id":"result"}],"connections":[]}`
 if _,_,err:=commitImageOperationBundle(db,project,flow,1,op,&task,false);err==nil{t.Fatal("duplicate task should roll back transaction")}
 var count int64;if err:=db.Model(&model.ImageOperation{}).Count(&count).Error;err!=nil||count!=0{t.Fatalf("operation leaked after rollback count=%d error=%v",count,err)}
 var stored model.Flow;if err:=db.First(&stored,"id = ?",flow.ID).Error;err!=nil||stored.Revision!=1{t.Fatalf("flow advanced after rollback: revision=%d error=%v",stored.Revision,err)}
 billingAssertBalance(t,db,user.ID,100,0)
}
func TestImageOperationSourceDeletionRetainsInputsUntilLastResultRemoved(t *testing.T){
 db:=imageOperationTestDB(t);user:=billingTestUser(t,db,100);project,flow:=imageOperationTestProject(t,db,user.ID);op,task:=imageOperationTestRecords(user.ID)
 flow.Data=`{"nodes":[{"id":"source"},{"id":"result"}],"connections":[]}`
 project,flow,err:=commitImageOperationBundle(db,project,flow,1,op,&task,false);if err!=nil{t.Fatal(err)}
 flow.Data=`{"nodes":[{"id":"result"}],"connections":[]}`
 project,flow,err=saveCanvasProjectBundle(db,project,flow,flow.Revision,nil);if err!=nil{t.Fatal(err)}
 var count int64;if err:=db.Model(&model.StorageObjectRef{}).Where("ref_type = ? AND ref_id = ? AND object_id = ?",model.StorageRefImageOperation,op.ID,"source").Count(&count).Error;err!=nil||count!=1{t.Fatalf("frozen input lost on source deletion count=%d error=%v",count,err)}
 flow.Data=`{"nodes":[],"connections":[]}`
 if _,_,err:=saveCanvasProjectBundle(db,project,flow,flow.Revision,nil);err!=nil{t.Fatal(err)}
 for _,record:=range []any{&model.ImageOperation{},&model.CanvasImageTask{},&model.StorageObjectRef{}}{if err:=db.Model(record).Count(&count).Error;err!=nil||count!=0{t.Fatalf("last result deletion retained %T count=%d error=%v",record,count,err)}}
}
func TestLocalImageOperationUnchangedFlowStillHonorsCAS(t *testing.T){
 db:=imageOperationTestDB(t);user:=billingTestUser(t,db,100);project,flow:=imageOperationTestProject(t,db,user.ID);op,_:=imageOperationTestRecords(user.ID);op.Execution="local-transform";op.Kind="grid_split";op.TaskID="";op.ResultNodeIDs=[]string{}
 if _,_,err:=commitImageOperationBundle(db,project,flow,0,op,nil,false);!errors.Is(err,ErrFlowRevisionConflict){t.Fatalf("unchanged flow bypassed CAS: %v",err)}
 _,saved,err:=commitImageOperationBundle(db,project,flow,flow.Revision,op,nil,false);if err!=nil{t.Fatal(err)};if saved.Revision!=flow.Revision{t.Fatalf("local create advanced unchanged Flow revision: %d -> %d",flow.Revision,saved.Revision)}
}
