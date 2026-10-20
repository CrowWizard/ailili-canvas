package handler

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strconv"

 "github.com/CrowWizard/canvas/service"
 "gorm.io/gorm"
)

func readImageOperationRequest(w http.ResponseWriter,r *http.Request,target any)bool{
 r.Body=http.MaxBytesReader(w,r.Body,2<<20)
 decoder:=json.NewDecoder(r.Body);decoder.DisallowUnknownFields()
 if decoder.Decode(target)!=nil||decoder.Decode(new(any))!=io.EOF{FailWithStatus(w,http.StatusBadRequest,"图片操作请求无效");return false};return true
}
func writeImageOperationError(w http.ResponseWriter,err error){if errors.Is(err,gorm.ErrRecordNotFound){FailWithStatus(w,http.StatusNotFound,"图片操作不存在");return};writeCanvasProjectError(w,err)}
func CreateImageOperation(w http.ResponseWriter,r *http.Request){var input service.ImageOperationCreateInput;if !readImageOperationRequest(w,r,&input){return};result,err:=service.CreateCurrentUserImageOperation(r.Context(),input);if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func UserImageOperationModels(w http.ResponseWriter,r *http.Request){result,err:=service.CurrentUserImageOperationModels(r.Context());if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func UserImageOperations(w http.ResponseWriter,r *http.Request){limit,_:=strconv.Atoi(r.URL.Query().Get("limit"));result,err:=service.CurrentUserImageOperations(r.Context(),r.URL.Query().Get("projectId"),limit);if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func UserImageOperation(w http.ResponseWriter,r *http.Request,id string){result,err:=service.CurrentUserImageOperation(r.Context(),id);if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func CompleteLocalImageOperation(w http.ResponseWriter,r *http.Request,id string){var input service.ImageOperationLocalInput;if !readImageOperationRequest(w,r,&input){return};result,err:=service.CompleteCurrentUserLocalImageOperation(r.Context(),id,input);if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func RetryImageOperation(w http.ResponseWriter,r *http.Request,id string){var input struct{ExpectedFlowRevision int `json:"expectedFlowRevision"`};if !readImageOperationRequest(w,r,&input){return};result,err:=service.RetryCurrentUserImageOperation(r.Context(),id,input.ExpectedFlowRevision);if err!=nil{writeImageOperationError(w,err);return};OK(w,result)}
func DeleteImageOperation(w http.ResponseWriter,r *http.Request,id string){if err:=service.DeleteCurrentUserImageOperation(r.Context(),id);err!=nil{writeImageOperationError(w,err);return};OK(w,nil)}
